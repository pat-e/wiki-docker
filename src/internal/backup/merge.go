package backup

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Work only on temporary rows. The live tables remain untouched until all
// identities, parents, file names and forward links have been resolved.
func prepareMerge(ctx context.Context, tx pgx.Tx, uploads string) (int, error) {
	_, err := tx.Exec(ctx, `
 CREATE TEMP TABLE user_map ON COMMIT DROP AS
 SELECT r.id old_id,coalesce((
   SELECT u.id FROM users u WHERE u.id=r.id OR lower(u.username)=lower(r.username)
   ORDER BY (u.id=r.id) DESC,u.id LIMIT 1
 ),r.id) new_id FROM r_users r;
 DELETE FROM r_users r USING user_map m,users u WHERE r.id=m.old_id AND u.id=m.new_id;
 UPDATE r_users r SET email='' FROM users u WHERE r.email<>'' AND lower(u.email)=lower(r.email);

 CREATE TEMP TABLE space_map ON COMMIT DROP AS
 SELECT r.id old_id,coalesce((
   SELECT s.id FROM spaces s WHERE s.id=r.id OR lower(s.slug)=lower(r.slug)
   ORDER BY (s.id=r.id) DESC,s.id LIMIT 1
 ),r.id) new_id FROM r_spaces r;
 DELETE FROM r_spaces r USING space_map m,spaces s WHERE r.id=m.old_id AND s.id=m.new_id;
 UPDATE r_pages r SET space_id=m.new_id FROM space_map m WHERE r.space_id=m.old_id;
 UPDATE r_import_history r SET target_space_id=m.new_id FROM space_map m WHERE r.target_space_id=m.old_id;

 UPDATE r_page_revisions r SET id=gen_random_uuid() FROM page_revisions v WHERE r.id=v.id;
 CREATE TEMP TABLE attachment_map ON COMMIT DROP AS
 SELECT r.id old_id,gen_random_uuid() new_id FROM r_attachments r JOIN attachments a ON r.id=a.id;
 UPDATE r_attachments r SET id=m.new_id FROM attachment_map m WHERE r.id=m.old_id;
 `)
	if err != nil {
		return 0, err
	}
	for _, col := range []string{"spaces.created_by", "pages.created_by", "pages.updated_by", "pages.deleted_by", "page_revisions.created_by", "page_permissions.user_id", "attachments.uploaded_by", "page_bookmarks.user_id", "user_scratchpads.user_id", "user_pinned_images.user_id", "import_history.imported_by"} {
		table, field, _ := strings.Cut(col, ".")
		if _, err := tx.Exec(ctx, "UPDATE r_"+table+" r SET "+field+"=m.new_id FROM user_map m WHERE r."+field+"=m.old_id AND m.old_id<>m.new_id"); err != nil {
			return 0, err
		}
	}
	// Avoid making orphan copies of existing users' personal images.
	rows, err := tx.Query(ctx, `DELETE FROM r_user_pinned_images r USING user_pinned_images p
 WHERE r.user_id=p.user_id AND NOT EXISTS(SELECT FROM r_attachments a WHERE a.storage_name=r.storage_name)
 RETURNING r.storage_name`)
	if err != nil {
		return 0, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	for _, name := range names {
		if err := os.Remove(filepath.Join(uploads, name)); err != nil {
			return 0, err
		}
	}
	renamed, err := mapPages(ctx, tx)
	if err != nil {
		return 0, err
	}
	for _, table := range []string{"page_revisions", "page_permissions", "attachments", "page_bookmarks"} {
		if _, err := tx.Exec(ctx, "UPDATE r_"+table+" r SET page_id=m.new_id FROM page_map m WHERE r.page_id=m.old_id AND m.old_id<>m.new_id"); err != nil {
			return 0, err
		}
	}
	return renamed, rewriteLinks(ctx, tx)
}

type page struct {
	id, space, parent, title, lower, slug string
	active                                bool
	fresh                                 string
}

type titleKey struct{ space, parent, title string }
type slugKey struct{ space, slug string }

func mapPages(ctx context.Context, tx pgx.Tx) (int, error) {
	ids := map[string]string{}
	titles := map[titleKey]bool{}
	slugs := map[slugKey]bool{}
	children := map[string][]page{}
	count := 0
	for _, table := range []string{"pages", "r_pages"} {
		rows, err := tx.Query(ctx, "SELECT id,space_id,coalesce(parent_id::text,''),title,lower(title),slug,deleted_at IS NULL,gen_random_uuid() FROM "+table+" ORDER BY id")
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var p page
			if err := rows.Scan(&p.id, &p.space, &p.parent, &p.title, &p.lower, &p.slug, &p.active, &p.fresh); err != nil {
				rows.Close()
				return 0, err
			}
			if table == "pages" {
				ids[p.id] = p.id
				if p.active {
					titles[titleKey{p.space, p.parent, p.lower}] = true
					slugs[slugKey{p.space, p.slug}] = true
				}
			} else {
				children[p.parent] = append(children[p.parent], p)
				count++
			}
		}
		if err := rows.Err(); err != nil {
			return 0, err
		}
	}
	// Traverse roots first. Reserve incoming slugs before choosing suffixes
	// so a conflict cannot steal a non-colliding page's original slug.
	reserved := map[slugKey]bool{}
	reservedTitles := map[titleKey]bool{}
	for _, siblings := range children {
		for _, p := range siblings {
			if p.active {
				reserved[slugKey{p.space, p.slug}] = true
				reservedTitles[titleKey{p.space, p.parent, p.lower}] = true
			}
		}
	}
	queue := children[""]
	mapping := make([][]any, 0, count)
	renamed := 0
	for i := 0; i < len(queue); i++ {
		p := queue[i]
		queue = append(queue, children[p.id]...)
		parent := ids[p.parent]
		title := titleKey{p.space, parent, p.lower}
		slug := slugKey{p.space, p.slug}
		id := p.id
		if ids[p.id] != "" || p.active && (titles[title] || slugs[slug]) {
			id = p.fresh
			renamed++
			for n := 1; ; n++ {
				suffix := " (restored)"
				if n > 1 {
					suffix = fmt.Sprintf(" (restored %d)", n)
				}
				title.title = p.lower + suffix
				if !titles[title] && !reservedTitles[titleKey{p.space, p.parent, title.title}] {
					p.title += suffix
					break
				}
			}
			for n := 1; ; n++ {
				slug.slug = p.slug + "-restored"
				if n > 1 {
					slug.slug += fmt.Sprintf("-%d", n)
				}
				if !slugs[slug] && !reserved[slug] {
					break
				}
			}
		}
		if p.active {
			titles[title] = true
			slugs[slug] = true
		}
		ids[p.id] = id
		mapping = append(mapping, []any{p.id, id, parent, p.title, slug.slug})
	}
	if len(mapping) != count {
		return 0, ErrInvalid // Cycle or missing parent.
	}
	if _, err := tx.Exec(ctx, "CREATE TEMP TABLE page_map(old_id text PRIMARY KEY,new_id text,parent text,title text,slug text) ON COMMIT DROP"); err != nil {
		return 0, err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"page_map"}, []string{"old_id", "new_id", "parent", "title", "slug"}, pgx.CopyFromRows(mapping)); err != nil {
		return 0, err
	}
	_, err := tx.Exec(ctx, `UPDATE r_pages r SET id=m.new_id::uuid,parent_id=nullif(m.parent,'')::uuid,title=m.title,slug=m.slug FROM page_map m WHERE r.id=m.old_id::uuid;
 ALTER TABLE page_map ALTER COLUMN old_id TYPE uuid USING old_id::uuid, ALTER COLUMN new_id TYPE uuid USING new_id::uuid`)
	return renamed, err
}

var internalURL = regexp.MustCompile(`(?i)/(?:p|api/attachments)/[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}\b`)

func rewriteLinks(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `SELECT '/p/'||old_id,'/p/'||new_id FROM page_map WHERE old_id<>new_id
 UNION ALL SELECT '/api/attachments/'||old_id,'/api/attachments/'||new_id FROM attachment_map`)
	if err != nil {
		return err
	}
	replacements := map[string]string{}
	for rows.Next() {
		var before, after string
		if err := rows.Scan(&before, &after); err != nil {
			rows.Close()
			return err
		}
		replacements[before] = after
	}
	if rows.Err() != nil || len(replacements) == 0 {
		return rows.Err()
	}
	rewrite := func(url string) string {
		if next, ok := replacements[strings.ToLower(url)]; ok {
			return next
		}
		return url
	}
	for _, table := range []string{"r_pages", "r_page_revisions"} {
		if _, err := tx.Exec(ctx, "DECLARE docs CURSOR FOR SELECT id,content_json::text,content_html FROM "+table); err != nil {
			return err
		}
		for {
			rows, err := tx.Query(ctx, "FETCH 16 FROM docs")
			if err != nil {
				return err
			}
			docs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ ID, JSON, HTML string }])
			if err != nil {
				return err
			}
			if len(docs) == 0 {
				break
			}
			for _, d := range docs {
				raw := internalURL.ReplaceAllStringFunc(d.JSON, rewrite)
				html := internalURL.ReplaceAllStringFunc(d.HTML, rewrite)
				if raw != d.JSON || html != d.HTML {
					if _, err := tx.Exec(ctx, "UPDATE "+table+" SET content_json=$1::jsonb,content_html=$2 WHERE id=$3", raw, html, d.ID); err != nil {
						return err
					}
				}
			}
		}
		if _, err := tx.Exec(ctx, "CLOSE docs"); err != nil {
			return err
		}
	}
	return nil
}

// Hard links publish complete files without ever replacing a live path.
// The staging tree and uploads are both inside DATA_DIR.
func (s *Service) mergeFiles(ctx context.Context, tx pgx.Tx, uploads string, added *[]string) error {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return walkFiles(uploads, func(name string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		src, err := filepath.Rel(s.dir, filepath.Join(uploads, name))
		if err != nil {
			return err
		}
		target := name
		for {
			dst := filepath.Join("uploads", target)
			if err := root.MkdirAll(filepath.Dir(dst), 0700); err != nil {
				return err
			}
			err = root.Link(src, dst)
			if errors.Is(err, fs.ErrExist) {
				target = rand.Text() + filepath.Ext(name)
				continue
			}
			if err != nil {
				return err
			}
			*added = append(*added, s.path(dst))
			break
		}
		if name != target {
			for _, table := range []string{"r_attachments", "r_user_pinned_images"} {
				if _, err := tx.Exec(ctx, "UPDATE "+table+" SET storage_name=$1 WHERE storage_name=$2", target, name); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

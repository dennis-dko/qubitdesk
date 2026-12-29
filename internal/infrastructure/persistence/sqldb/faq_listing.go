package sqldb

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

func (r *FAQArticleRepository) List(
	ctx context.Context,
	filter repository.FAQFilter,
) ([]*model.FAQArticle, uint, error) {
	condition, args := articlesAllowed(filter)

	var total uint

	if err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(*) FROM faq_articles WHERE "+condition), args...).Scan(&total); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	order, places := articleOrder(filter.Sort)

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT "+faqArticleColumns+" FROM faq_articles WHERE "+condition+
		" ORDER BY "+order+" LIMIT ? OFFSET ?"),
		slices.Concat(args, places, []any{filter.Limit, (max(filter.Page, 1) - 1) * filter.Limit})...)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	articles := make([]*model.FAQArticle, 0)

	for rows.Next() {
		article, scanErr := scanFAQArticle(rows)
		if scanErr != nil {
			return nil, 0, apperror.Internal(scanErr)
		}

		articles = append(articles, article)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	return articles, total, nil
}

func (r *FAQArticleRepository) Breakdown(
	ctx context.Context,
	filter repository.FAQFilter,
) ([]model.FAQArticleCount, error) {
	condition, args := articlesAllowed(filter)

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT category_id, COUNT(*) FROM faq_articles WHERE "+condition+
		" GROUP BY category_id ORDER BY category_id"), args...)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	counts := make([]model.FAQArticleCount, 0)

	for rows.Next() {
		var count model.FAQArticleCount

		if err := rows.Scan(&count.CategoryID, &count.Articles); err != nil {
			return nil, apperror.Internal(err)
		}

		counts = append(counts, count)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return counts, nil
}

// articlesAllowed is the condition a filter's articles meet and its arguments.
func articlesAllowed(filter repository.FAQFilter) (string, []any) {
	where := []string{"visibility IN " + marks(len(filter.Visibilities))}

	args := make([]any, 0, len(filter.Visibilities))
	for _, visibility := range filter.Visibilities {
		args = append(args, string(visibility))
	}

	if len(filter.IDs) > 0 {
		where = append(where, "id IN "+marks(len(filter.IDs)))
		args = append(args, arguments(filter.IDs)...)
	}

	if len(filter.CategoryIDs) > 0 {
		where = append(where, "category_id IN "+marks(len(filter.CategoryIDs)))
		args = append(args, arguments(filter.CategoryIDs)...)
	}

	if filter.ValidOnly {
		where = append(where, "valid = ?")
		args = append(args, true)
	}

	for _, word := range filter.Words {
		held := "LOWER(title) LIKE ? ESCAPE '!' OR LOWER(keywords) LIKE ? ESCAPE '!' OR LOWER(body) LIKE ? ESCAPE '!'"
		pattern := likePattern(word)
		args = append(args, pattern, pattern, pattern)

		if id, numbered := model.FAQNumbered(word); numbered {
			held += " OR id = ?"
			args = append(args, id)
		}

		where = append(where, "("+held+")")
	}

	return strings.Join(where, " AND "), args
}

// articleOrder is the ORDER BY a sort asks for with its arguments, chosen from a
// fixed set rather than written from it.
func articleOrder(sort repository.FAQSort) (string, []any) {
	direction := "DESC"
	if sort.Ascending {
		direction = "ASC"
	}

	switch sort.By {
	case repository.FAQByNumber:
		return "id " + direction, nil
	case repository.FAQByTitle:
		return "LOWER(title) " + direction + ", " + tieOrder, nil
	case repository.FAQByLanguage:
		return "CASE WHEN language = '' THEN 1 ELSE 0 END, language " + direction + ", " + tieOrder, nil
	case repository.FAQByVisibility:
		return placedOrder("visibility", model.FAQVisibilities(), direction, tieOrder)
	case repository.FAQByCategory:
		return placedOrder("category_id", sort.Order, direction, tieOrder)
	case repository.FAQByChangedBy:
		const who = "(SELECT LOWER(u.name) FROM users u WHERE u.id = faq_articles.updated_by)"

		return "CASE WHEN " + who + " IS NULL THEN 1 ELSE 0 END, " + who + " " + direction + ", " + tieOrder, nil
	}

	return "updated_at " + direction + ", id " + direction, nil
}

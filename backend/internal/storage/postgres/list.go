package postgres

import (
	"context"
	"strings"
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// likePattern превращает строку поиска в шаблон ILIKE «содержит».
// % и _ из запроса экранируются и ищутся как обычные символы. пустой поиск — без фильтра
func likePattern(search string) *string {
	if search == "" {
		return nil
	}
	p := "%" + likeEscaper.Replace(search) + "%"
	return &p
}

// pageTotal берёт total из первой строки страницы. если страница пустая из-за
// большого offset, строк нет и total приходится посчитать отдельно
func pageTotal(ctx context.Context, firstRowTotal int64, rows int, offset int32,
	count func(context.Context) (int64, error),
) (int64, error) {
	if rows > 0 {
		return firstRowTotal, nil
	}
	if offset == 0 {
		return 0, nil
	}
	return count(ctx)
}

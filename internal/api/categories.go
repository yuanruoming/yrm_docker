package api

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// checkCategoryName cleans a category name and rejects one that is in use by another
// category than id (0 = a new one).
func (s *Server) checkCategoryName(raw string, id int64) (string, error) {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		return "", errors.New("category name required")
	case utf8.RuneCountInString(name) > 20:
		return "", errors.New("use 20 characters or fewer")
	case strings.EqualFold(name, "Other"):
		return "", errors.New("apps without a category are already listed as Other")
	}
	list, err := s.store.ListCategories()
	if err != nil {
		return "", err
	}
	for _, c := range list {
		if c.ID != id && strings.EqualFold(c.Name, name) {
			return "", errors.New("this category already exists")
		}
	}
	return name, nil
}

package flashduty

import "context"

// List lists monitor folders in the caller's default scope. It preserves the
// original SDK method name; use ReadList to choose the scope.
func (s *RuleFoldersService) List(ctx context.Context) (*[]FolderListItem, *Response, error) {
	return s.ReadList(ctx, nil)
}

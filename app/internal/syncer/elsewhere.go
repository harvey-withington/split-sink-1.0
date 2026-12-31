package syncer

import "errors"

// errElsewhere means that the everyday app syncs this very folder. Two apps
// would undo each other's work, as a project's memory is in its folder.
var errElsewhere = errors.New("the everyday Split Sink has this folder on its list; use another copy of the project here, such as a new clone, or remove it from the list there")

// Listed is the project folders on the list that is kept in dir.
func Listed(dir string) ([]string, error) {
	projects, err := loadKnown(dir)
	roots := make([]string, 0, len(projects))
	for _, k := range projects {
		roots = append(roots, k.Root)
	}
	return roots, err
}

// IsElsewhere says whether the everyday app syncs the project at root, so that
// this one won't.
func (s *Syncer) IsElsewhere(root string) bool { return errors.Is(s.free(root), errElsewhere) }

// free is an error if another app has the project at root.
func (s *Syncer) free(root string) error {
	if s.Elsewhere == nil {
		return nil
	}
	roots, err := s.Elsewhere()
	if err != nil {
		return err
	}
	for _, other := range roots {
		if sameRoot(other, root) {
			return errElsewhere
		}
	}
	return nil
}

package appcore

import (
	"context"

	"devtools/core/projects"
)

// Projects gives the pages the projects and the one each session is in, for
// one source of sessions.
type Projects struct {
	deps *Holder
}

// NewProjects returns the service.
func NewProjects(deps *Holder) *Projects { return &Projects{deps: deps} }

// List returns the projects of the source, the most used first.
func (p *Projects) List(ctx context.Context, source string) ([]projects.Project, error) {
	src, err := p.deps.source(source)
	if err != nil {
		return nil, err
	}
	return src.Projects.List(ctx)
}

// SetSessionProject assigns the session with the id to a project, registered if
// new; "" returns it to the one of its working directory.
func (p *Projects) SetSessionProject(ctx context.Context, source, id, projectName string) error {
	src, err := p.deps.source(source)
	if err != nil {
		return err
	}
	return src.Projects.SetSessionProject(ctx, id, projectName)
}

// Rename renames a project and returns its new name.
func (p *Projects) Rename(ctx context.Context, source, name, newName string) (projects.ProjectName, error) {
	src, err := p.deps.source(source)
	if err != nil {
		return projects.ProjectName{}, err
	}
	return src.Projects.Rename(ctx, name, newName)
}

// Merge moves everything of one project into another and returns the name of
// that one.
func (p *Projects) Merge(ctx context.Context, source, from, into string) (projects.ProjectName, error) {
	src, err := p.deps.source(source)
	if err != nil {
		return projects.ProjectName{}, err
	}
	return src.Projects.Merge(ctx, from, into)
}

// Delete removes a project; its sessions go back to automatic.
func (p *Projects) Delete(ctx context.Context, source, name string) error {
	src, err := p.deps.source(source)
	if err != nil {
		return err
	}
	return src.Projects.Delete(ctx, name)
}

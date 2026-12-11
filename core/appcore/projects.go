package appcore

import (
	"context"

	"devtools/core/projects"
)

// Projects gives the pages the projects and the one each session is in.
type Projects struct {
	deps *Holder
}

// NewProjects returns the service.
func NewProjects(deps *Holder) *Projects { return &Projects{deps: deps} }

// List returns the projects, the most used first.
func (p *Projects) List(ctx context.Context) ([]projects.Project, error) {
	d, err := p.deps.Get()
	if err != nil {
		return nil, err
	}
	return d.Projects.List(ctx)
}

// SetSessionProject assigns the session with the id to a project, registered if
// new; "" returns it to the one of its working directory.
func (p *Projects) SetSessionProject(ctx context.Context, id, projectName string) error {
	d, err := p.deps.Get()
	if err != nil {
		return err
	}
	return d.Projects.SetSessionProject(ctx, id, projectName)
}

// Rename renames a project and returns its new name.
func (p *Projects) Rename(ctx context.Context, name, newName string) (projects.ProjectName, error) {
	d, err := p.deps.Get()
	if err != nil {
		return projects.ProjectName{}, err
	}
	return d.Projects.Rename(ctx, name, newName)
}

// Merge moves everything of one project into another and returns the name of
// that one.
func (p *Projects) Merge(ctx context.Context, from, into string) (projects.ProjectName, error) {
	d, err := p.deps.Get()
	if err != nil {
		return projects.ProjectName{}, err
	}
	return d.Projects.Merge(ctx, from, into)
}

// Delete removes a project; its sessions go back to automatic.
func (p *Projects) Delete(ctx context.Context, name string) error {
	d, err := p.deps.Get()
	if err != nil {
		return err
	}
	return d.Projects.Delete(ctx, name)
}

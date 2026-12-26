/******************************************************************************/
/* gpu_application.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/display"
)

const (
	engineVersionMajor = int(1)
	engineVersionMinor = int(0)
	engineVersionPatch = int(0)
)

type GPUApplication struct {
	InitialPresentMode display.PresentMode
	RequestRayQueries  bool
	requestIndirect    bool
	Name               string
	Version            GPUApplicationVersion
	Instances          []*GPUApplicationInstance
}

type GPUApplicationVersion struct {
	Major int
	Minor int
	Patch int
}

func (g *GPUApplication) Setup(name string, version GPUApplicationVersion) {
	g.Name = name
	g.Version = version
}

func (g *GPUApplication) IsValid() bool { return len(g.Instances) > 0 }

func (g *GPUApplication) FirstInstance() *GPUApplicationInstance {
	return g.Instances[0]
}

func (g *GPUApplication) Instance(index int) (*GPUApplicationInstance, bool) {
	if index < 0 || index > len(g.Instances) {
		slog.Error("index out of range for the instances", "has", len(g.Instances), "wants", index)
		return nil, false
	}
	return g.Instances[index], true
}

func (g *GPUApplication) ApplicationVersion() (major int, minor int, patch int) {
	return g.Version.Major, g.Version.Minor, g.Version.Patch
}

func (g *GPUApplication) EngineVersion() (major int, minor int, patch int) {
	return engineVersionMajor, engineVersionMinor, engineVersionPatch
}

func (g *GPUApplication) CreateInstance(window RenderingContainer, assets assets.Database) (*GPUApplicationInstance, error) {
	slog.Info("creating kaiju gpu instance")
	g.Instances = append(g.Instances, &GPUApplicationInstance{})
	if err := g.Instances[len(g.Instances)-1].Initialize(window, g, assets); err != nil {
		if !g.Instances[len(g.Instances)-1].IsValid() {
			g.Instances = g.Instances[:len(g.Instances)-1]
		}
		return nil, err
	}
	return g.Instances[len(g.Instances)-1], nil
}

func (g *GPUApplication) Destroy() {
	for i := range g.Instances {
		g.Instances[i].Destroy()
	}
}

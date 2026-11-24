package icon_viewer

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_areas"
	"kaijuengine.com/klib"
)

var ExampleArea = editor_areas.AreaType{
	Key:            klib.NewKey("com.kaiju.area_icon_viewer", "Icon Viewer"),
	HandlerFactory: func() editor_areas.AreaHandlerInterface { return &IconViewerHandler{} },
	Flags:          editor_areas.AreaCapabilityFlagDockable | editor_areas.AreaCapabilityFlagDiscoverable,
}

func init() {
	editor_areas.Register(ExampleArea)
}

type IconViewerHandler struct{}

func (h *IconViewerHandler) Open(area *editor_areas.Area, ed editor_areas.EditorAreaInterface) {
	h.loadAtlasView(area, ed, "kaijuicons_regular")
}

func (h *IconViewerHandler) loadAtlasView(area *editor_areas.Area, ed editor_areas.EditorAreaInterface, name string) {
	name += "_atlas_view.html"
	if _, err := area.HTMLContainer(ed, name, nil, nil); err != nil {
		slog.Info(fmt.Sprintf("'%s' doesn't exist! Generating it now...", name))
	}
	if _, err := area.HTMLContainer(ed, name, nil, nil); err != nil {
		slog.Error(fmt.Sprintf("Failed to retrieve '%s'", name))
		return
	}
}

func (h *IconViewerHandler) Close(area *editor_areas.Area, ed editor_areas.EditorAreaInterface) {
}

func (h *IconViewerHandler) FocusInterface(ed editor_areas.EditorAreaInterface) {
}

func (h *IconViewerHandler) BlurInterface(ed editor_areas.EditorAreaInterface) {
}

func (h *IconViewerHandler) Update(area *editor_areas.Area, ed editor_areas.EditorAreaInterface, deltaTime float64, posx, posy, width, height float32) {
}

func (h *IconViewerHandler) GetOverlayDimensions() (float32, float32) {
	return -1, -1
}

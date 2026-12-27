// Package mesh_terrain edits indexed triangle meshes by replaying a stack
// of layers. Sources in operations are immutable snapshots.
package mesh_terrain

import "kaijuengine.com/matrix"

type Mesh struct {
	Water        []WaterSurface            `json:"-"` // evaluated separately from solid geometry
	Positions    []matrix.Vec3             `json:"positions"`
	Indices      []uint32                  `json:"indices"`
	Normals      []matrix.Vec3             `json:"normals,omitempty"`
	NormalGroups []uint32                  `json:"normalGroups,omitempty"` // matching nonzero groups share normals at coincident positions
	UVs          []matrix.Vec2             `json:"uvs,omitempty"`
	Colors       []matrix.Color            `json:"colors,omitempty"`
	Weights      map[string][]matrix.Float `json:"weights,omitempty"`
	Sections     []int                     `json:"sections,omitempty"` // one per face, nil for a single section
	Pivot        matrix.Vec3               `json:"pivot,omitzero"`
}

type Raster struct {
	Width  int            `json:"width"`
	Height int            `json:"height"`
	Values []matrix.Float `json:"values"`
	Colors []matrix.Color `json:"colors,omitempty"` // straight RGBA, independent of scalar heights
}

type Operation struct {
	PCGGroup               string           `json:"pcgGroup,omitempty"`
	PointWrites            []TerrainPoint   `json:"pointWrites,omitempty"`
	PointBounds            *PointBounds     `json:"pointBounds,omitempty"`
	Subpriority            int              `json:"subpriority,omitempty"`
	Selection              *ElementEdit     `json:"selection,omitempty"`
	Tool                   string           `json:"tool"`
	SegmentsY              int              `json:"segmentsY,omitempty"`
	ShapeVersion           uint8            `json:"shapeVersion,omitempty"` // Preserve topology and vertex order of existing shape operations.
	ShapePivot             string           `json:"shapePivot,omitempty"`
	ShapeGroups            string           `json:"shapeGroups,omitempty"`
	ShapeUVScale           matrix.Float     `json:"shapeUVScale,omitempty"`
	ShapeWorldUV           bool             `json:"shapeWorldUV,omitempty"`
	ShapeRadius            matrix.Float     `json:"shapeRadius,omitempty"`
	ShapeMinorRadius       matrix.Float     `json:"shapeMinorRadius,omitempty"`
	ShapeLength            matrix.Float     `json:"shapeLength,omitempty"`
	ShapeHeadLength        matrix.Float     `json:"shapeHeadLength,omitempty"`
	ShapeSlices            int              `json:"shapeSlices,omitempty"`
	ShapeExpand            bool             `json:"shapeExpand,omitempty"`
	ShapeStep              matrix.Vec3      `json:"shapeStep,omitzero"`
	ShapeAngle             matrix.Float     `json:"shapeAngle,omitempty"`
	PatternSpacing         string           `json:"patternSpacing,omitempty"`
	PatternAxis            string           `json:"patternAxis,omitempty"`
	PatternPlane           string           `json:"patternPlane,omitempty"`
	PatternRows            int              `json:"patternRows,omitempty"`
	PatternRowSpacing      string           `json:"patternRowSpacing,omitempty"`
	PatternExtent          matrix.Float     `json:"patternExtent,omitempty"`
	PatternStep            matrix.Float     `json:"patternStep,omitempty"`
	PatternCentered        bool             `json:"patternCentered,omitempty"`
	PatternRowExtent       matrix.Float     `json:"patternRowExtent,omitempty"`
	PatternRowStep         matrix.Float     `json:"patternRowStep,omitempty"`
	PatternRowsCentered    bool             `json:"patternRowsCentered,omitempty"`
	PatternRadius          matrix.Float     `json:"patternRadius,omitempty"`
	PatternStart           matrix.Float     `json:"patternStart,omitempty"`
	PatternEnd             matrix.Float     `json:"patternEnd,omitempty"`
	PatternShift           matrix.Float     `json:"patternShift,omitempty"`
	PatternOriented        bool             `json:"patternOriented,omitempty"`
	PatternPadding         matrix.Vec3      `json:"patternPadding,omitzero"`
	PatternIgnoreTransform bool             `json:"patternIgnoreTransform,omitempty"`
	PatternShowBounds      bool             `json:"patternShowBounds,omitempty"`
	PatternProject         bool             `json:"patternProject,omitempty"`
	PatternOffset          matrix.Float     `json:"patternOffset,omitempty"`
	PatternHide            bool             `json:"patternHide,omitempty"`
	PatternElements        string           `json:"patternElements,omitempty"`
	PatternRelative        bool             `json:"patternRelative,omitempty"`
	PatternOutput          string           `json:"patternOutput,omitempty"`
	PatternRotate          bool             `json:"patternRotate,omitempty"`
	PatternEndRotation     matrix.Vec3      `json:"patternEndRotation,omitzero"`
	PatternMove            bool             `json:"patternMove,omitempty"`
	PatternEndDelta        matrix.Vec3      `json:"patternEndDelta,omitzero"`
	PatternResize          bool             `json:"patternResize,omitempty"`
	PatternEndScale        matrix.Vec3      `json:"patternEndScale,omitzero"`
	PatternUniform         bool             `json:"patternUniform,omitempty"`
	PatternJitterRotation  matrix.Vec3      `json:"patternJitterRotation,omitzero"`
	PatternJitterDelta     matrix.Vec3      `json:"patternJitterDelta,omitzero"`
	PatternJitterScale     matrix.Vec3      `json:"patternJitterScale,omitzero"`
	Label                  string           `json:"label,omitempty"`
	Hidden                 bool             `json:"hidden,omitempty"`
	Center                 matrix.Vec3      `json:"center,omitzero"`
	Normal                 matrix.Vec3      `json:"normal,omitzero"`
	Delta                  matrix.Vec3      `json:"delta,omitzero"`
	Size                   matrix.Vec3      `json:"size,omitzero"`
	Rotation               matrix.Vec3      `json:"rotation,omitzero"`
	Scale                  matrix.Vec3      `json:"scale,omitzero"`
	Radius                 matrix.Float     `json:"radius,omitempty"`
	Strength               matrix.Float     `json:"strength,omitempty"`
	Falloff                matrix.Float     `json:"falloff,omitempty"`
	Value                  matrix.Float     `json:"value,omitempty"`
	Frequency              matrix.Float     `json:"frequency,omitempty"`
	Seed                   int              `json:"seed,omitempty"`
	Iterations             int              `json:"iterations,omitempty"`
	Segments               int              `json:"segments,omitempty"`
	SegmentsX              int              `json:"segmentsX,omitempty"`
	SegmentsZ              int              `json:"segmentsZ,omitempty"`
	Section                int              `json:"section,omitempty"`
	OtherSection           int              `json:"otherSection,omitempty"`
	CutGrid                bool             `json:"cutGrid,omitempty"`
	SectionsX              int              `json:"sectionsX,omitempty"`
	SectionsY              int              `json:"sectionsY,omitempty"`
	SectionsZ              int              `json:"sectionsZ,omitempty"`
	MaxTriangles           int              `json:"maxTriangles,omitempty"`
	Placement              string           `json:"placement,omitempty"`
	AlignNormal            bool             `json:"alignNormal,omitempty"`
	SnapBoundary           bool             `json:"snapBoundary,omitempty"`
	ShowSnapTargets        bool             `json:"showSnapTargets,omitempty"`
	SnapDistance           matrix.Float     `json:"snapDistance,omitempty"`
	SnapAngle              matrix.Float     `json:"snapAngle,omitempty"`
	SectionQuads           bool             `json:"sectionQuads,omitempty"`
	CornerAngle            matrix.Float     `json:"cornerAngle,omitempty"`
	MinSpan                int              `json:"minSpan,omitempty"`
	StepSize               matrix.Float     `json:"stepSize,omitempty"`
	EvenSteps              bool             `json:"evenSteps,omitempty"`
	NeighborFrames         bool             `json:"neighborFrames,omitempty"`
	MirrorCorners          bool             `json:"mirrorCorners,omitempty"`
	WeldEdges              bool             `json:"weldEdges,omitempty"`
	SkipRotation           bool             `json:"skipRotation,omitempty"`
	RecenterPivot          bool             `json:"recenterPivot,omitempty"`
	PathLabel              string           `json:"pathLabel,omitempty"`
	WaterID                string           `json:"waterID,omitempty"`
	WaterMaterial          string           `json:"waterMaterial,omitempty"`
	WaterWidth             matrix.Float     `json:"waterWidth,omitempty"`
	WaterDepth             matrix.Float     `json:"waterDepth,omitempty"`
	WaterSpeed             matrix.Float     `json:"waterSpeed,omitempty"`
	WaterBank              matrix.Float     `json:"waterBank,omitempty"`
	WaterAngle             matrix.Float     `json:"waterAngle,omitempty"`
	WaterEdge              matrix.Float     `json:"waterEdge,omitempty"`
	WaterRamp              matrix.Float     `json:"waterRamp,omitempty"`
	WaterShelf             matrix.Float     `json:"waterShelf,omitempty"`
	WaterKnots             []matrix.Vec3    `json:"waterKnots,omitempty"`
	DrawMode               string           `json:"drawMode,omitempty"`
	PathSpacing            matrix.Float     `json:"pathSpacing,omitempty"`
	PathTarget             string           `json:"pathTarget,omitempty"`
	FitSurface             bool             `json:"fitSurface,omitempty"`
	MaxFitPoints           int              `json:"maxFitPoints,omitempty"`
	FitTolerance           matrix.Float     `json:"fitTolerance,omitempty"`
	OffsetAlong            string           `json:"offsetAlong,omitempty"`
	FrameWidth             matrix.Float     `json:"frameWidth,omitempty"`
	FrameUp                string           `json:"frameUp,omitempty"`
	Mode                   string           `json:"mode,omitempty"`
	InstanceMode           string           `json:"instanceMode,omitempty"`
	DrawAffectedBox        bool             `json:"drawAffectedBox,omitempty"`
	DrawGlobalBounds       bool             `json:"drawGlobalBounds,omitempty"`
	Cutter                 string           `json:"cutter,omitempty"` // built-in Boolean shape when Source is nil
	HeightBlend            string           `json:"heightBlend,omitempty"`
	BlendSoftness          matrix.Float     `json:"blendSoftness,omitempty"`
	ReachUp                matrix.Float     `json:"reachUp,omitempty"`
	ReachDown              matrix.Float     `json:"reachDown,omitempty"`
	WriteSurface           bool             `json:"writeSurface,omitempty"`
	WeightBlend            string           `json:"weightBlend,omitempty"`
	WeightSource           string           `json:"weightSource,omitempty"`
	Outputs                []ModifierOutput `json:"outputs,omitempty"`
	RelativeAxis           bool             `json:"relativeAxis,omitempty"`
	ClosestLimit           matrix.Float     `json:"closestLimit,omitempty"`
	CornerRadius           matrix.Float     `json:"cornerRadius,omitempty"`
	SelfMask               matrix.Float     `json:"selfMask,omitempty"`
	TextureComponent       string           `json:"textureComponent,omitempty"`
	AlphaCoverage          bool             `json:"alphaCoverage,omitempty"`
	AlphaLabel             string           `json:"alphaLabel,omitempty"`
	AlphaComponent         string           `json:"alphaComponent,omitempty"`
	coverageRaster         *Raster          // Resolved for one replay only.
	DetailError            matrix.Float     `json:"detailError,omitempty"`
	MaxEdge                matrix.Float     `json:"maxEdge,omitempty"`
	FrequencyZ             matrix.Float     `json:"frequencyZ,omitempty"`
	WorldNoise             bool             `json:"worldNoise,omitempty"`
	Lacunarity             matrix.Float     `json:"lacunarity,omitempty"`
	Persistence            matrix.Float     `json:"persistence,omitempty"`
	NoiseGamma             matrix.Float     `json:"noiseGamma,omitempty"`
	NoiseSmooth            matrix.Float     `json:"noiseSmooth,omitempty"`
	CageX                  int              `json:"cageX,omitempty"`
	CageY                  int              `json:"cageY,omitempty"`
	CageZ                  int              `json:"cageZ,omitempty"`
	Embedding              string           `json:"embedding,omitempty"`
	SplitCaps              bool             `json:"splitCaps,omitempty"`
	OperatorPadding        matrix.Vec3      `json:"operatorPadding,omitzero"`
	PreSimplify            matrix.Float     `json:"preSimplify,omitempty"`
	OuterValue             matrix.Float     `json:"outerValue,omitempty"`
	CosineWeight           bool             `json:"cosineWeight,omitempty"`
	SculptLayer            string           `json:"sculptLayer,omitempty"`
	DiscardUntouched       bool             `json:"discardUntouched,omitempty"`
	BoundaryFade           int              `json:"boundaryFade,omitempty"`
	UseWinding             bool             `json:"useWinding,omitempty"`
	TargetWinding          matrix.Float     `json:"targetWinding,omitempty"`
	ToolWinding            matrix.Float     `json:"toolWinding,omitempty"`
	CutterLocalBounds      bool             `json:"cutterLocalBounds,omitempty"`
	CutterWorldBounds      bool             `json:"cutterWorldBounds,omitempty"`
	HideCutterWire         bool             `json:"hideCutterWire,omitempty"`
	CutterSolid            string           `json:"cutterSolid,omitempty"`
	PathShape              string           `json:"pathShape,omitempty"`
	RimOnly                bool             `json:"rimOnly,omitempty"`
	Boundary               string           `json:"boundary,omitempty"`
	WeightThreshold        matrix.Float     `json:"weightThreshold,omitempty"`
	DensityScale           matrix.Float     `json:"densityScale,omitempty"`
	ProjectBack            bool             `json:"projectBack,omitempty"`
	ResampleUVs            bool             `json:"resampleUVs,omitempty"`
	EdgeFlips              bool             `json:"edgeFlips,omitempty"`
	PostIterations         int              `json:"postIterations,omitempty"`
	PostSmooth             matrix.Float     `json:"postSmooth,omitempty"`
	Smoothing              string           `json:"smoothing,omitempty"`
	SharpAngle             matrix.Float     `json:"sharpAngle,omitempty"`
	Mask                   string           `json:"mask,omitempty"`
	Channel                string           `json:"channel,omitempty"`
	Color                  matrix.Color     `json:"color,omitzero"`
	Points                 []matrix.Vec3    `json:"points,omitempty"`
	PathTangents           []matrix.Vec3    `json:"pathTangents,omitempty"`
	SpanTarget             matrix.Vec3      `json:"spanTarget,omitzero"`
	Raster                 *Raster          `json:"raster,omitempty"`
	Source                 *Mesh            `json:"source,omitempty"`
	Brush                  BrushOptions     `json:"brush,omitzero"`
}

type Layer struct {
	Priority   int          `json:"priority,omitempty"`
	Blend      string       `json:"blend,omitempty"`
	InvertMask bool         `json:"invertMask,omitempty"`
	Name       string       `json:"name"`
	Hidden     bool         `json:"hidden,omitempty"`
	Locked     bool         `json:"locked,omitempty"`
	Opacity    matrix.Float `json:"opacity"`
	Mask       string       `json:"mask,omitempty"`
	Operations []Operation  `json:"operations,omitempty"`
	Children   []Layer      `json:"children,omitempty"`
}

type Document struct {
	CollisionSurfaces         string         `json:"collisionSurfaces,omitempty"`
	StreamDistance            matrix.Float   `json:"streamDistance,omitempty"`
	HLODDistance              matrix.Float   `json:"hlodDistance,omitempty"`
	HLODCellSize              matrix.Float   `json:"hlodCellSize,omitempty"`
	HLODEdgeLength            matrix.Float   `json:"hlodEdgeLength,omitempty"`
	HLODLevels                []HLODLevel    `json:"hlodLevels,omitempty"`
	Definition                string         `json:"definition,omitempty"`
	DefinitionHash            string         `json:"definitionHash,omitempty"`
	Variants                  []BuildVariant `json:"variants,omitempty"`
	Profiles                  []BuildProfile `json:"profiles,omitempty"`
	GridSize                  matrix.Float   `json:"gridSize,omitempty"`
	OutputChannels            string         `json:"outputChannels,omitempty"`
	TextureChannels           string         `json:"textureChannels,omitempty"`
	RuntimeVirtualTexture     string         `json:"runtimeVirtualTexture,omitempty"`
	AdditionalVirtualTextures [3]string      `json:"additionalVirtualTextures,omitzero"`
	ChannelTexelWidth         matrix.Float   `json:"channelTexelWidth,omitempty"`
	Presets                   []ToolPreset   `json:"presets,omitempty"`
	ID                        string         `json:"id"`
	Version                   int            `json:"version"`
	Name                      string         `json:"name"`
	Material                  string         `json:"material,omitempty"`
	Collision                 bool           `json:"collision,omitempty"`
	SectionTriangleLimit      int            `json:"sectionTriangleLimit,omitempty"`
	Base                      Mesh           `json:"base"`
	Layers                    []Layer        `json:"layers"`
	Foliage                   []Foliage      `json:"foliage,omitempty"`
}

type Session struct {
	Doc        Document
	Mesh       Mesh
	Placements []Placement
	Active     int // depth-first layer index
	Revision   uint64
	Dirty      bool
	Path       string
	history    history
	saved      [32]byte
}

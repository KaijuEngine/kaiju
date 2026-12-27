package terrainvt

// Stats captures one cache after its most recent update. Bytes counts
// the images visible to samplers. The work counters describe that update.
type Stats struct {
	Format           string `json:"format"`
	AtlasBytes       int    `json:"atlasBytes"`
	Adaptive         bool   `json:"adaptive"`
	Regions          int    `json:"regions"`
	RegionCapacity   int    `json:"regionCapacity"`
	RegionEvictions  int    `json:"regionEvictions"`
	GPUPages         int    `json:"gpuPages"`
	DirectPages      int    `json:"directPages"`
	DirectResident   int    `json:"directResident"`
	DirectBytes      int    `json:"directBytes"` // uncompressed texel bytes written directly this update
	CPUPages         int    `json:"cpuPages"`
	BakedPages       int    `json:"bakedPages"`
	GPUBatches       int    `json:"gpuBatches"`
	GPUFallbacks     int    `json:"gpuFallbacks"`
	GPULoaded        int    `json:"gpuLoaded"` // successful GPU page rasterizations since cache creation
	GPUError         string `json:"gpuError"`
	BakedLevels      int    `json:"bakedLevels"`
	BakedBytes       int    `json:"bakedBytes"`
	Resident         int    `json:"resident"`
	Capacity         int    `json:"capacity"`
	Pending          int    `json:"pending"`
	Updated          int    `json:"updated"`
	Evicted          int    `json:"evicted"`
	Dirty            int    `json:"dirty"`
	VirtualSide      int    `json:"virtualSide"`
	PhysicalSide     int    `json:"physicalSide"`
	TileSize         int    `json:"tileSize"`
	Border           int    `json:"border"`
	MipPages         int    `json:"mipPages"`
	Bytes            int    `json:"bytes"`
	FeedbackID       int    `json:"feedbackId"`
	FeedbackRequests int    `json:"feedbackRequests"`
}

package publish

import (
	"errors"
	"path"
	"slices"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

// ReadRaster resolves a Content texture or project-relative source image.
// Capture the original samples so reimporting a texture cannot change a layer.
func ReadRaster(files *pfs.FileSystem, cache *db.Cache, imagePath, textureID string, width, height int) (*mt.Raster, error) {
	if textureID != "" {
		if imagePath != "" {
			return nil, errors.New("choose one of image, texture or raster")
		}
		if width != 0 || height != 0 {
			return nil, errors.New("raw dimensions require an R16 image")
		}
		if textureID == assets.TextureSquare {
			return &mt.Raster{Width: 1, Height: 1, Values: []matrix.Float{1}}, nil
		}
		if cache == nil || files == nil {
			return nil, errors.New("select a texture in an open project")
		}
		cc, err := cache.Read(textureID)
		if err != nil || !cc.IsTexture() || cc.Missing || !strings.HasPrefix(cc.Path, "Content/") {
			return nil, errors.New("expected a project texture ID")
		}
		// Embedded textures have no standalone source. Verify the imported
		// PNG's ownership and digest before reading it from the product cache.
		if cc.Virtual {
			if err := db.ValidateTextureProduct(files, cc); err != nil {
				return nil, err
			}
			f, err := files.Open(cc.Product)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			return mt.ReadRaster(f, ".png", 0, 0)
		}
		imagePath = cc.Path
	}
	ext := strings.ToLower(path.Ext(imagePath))
	if ext != ".r16" && (width != 0 || height != 0) {
		return nil, errors.New("raw dimensions require an R16 image")
	}
	if files == nil || !(strings.HasPrefix(imagePath, "Content/") || strings.HasPrefix(imagePath, "Imports/")) || !slices.Contains(mt.RasterExtensions(), strings.TrimPrefix(ext, ".")) {
		return nil, errors.New("use a project-relative terrain image under Content/ or Imports/")
	}
	if err := db.ValidateSourcePath(files, imagePath); err != nil {
		return nil, err
	}
	f, err := files.Open(imagePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return mt.ReadRaster(f, ext, width, height)
}

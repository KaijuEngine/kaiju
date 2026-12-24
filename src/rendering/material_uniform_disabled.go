//go:build !uniformmaps

package rendering

// CookUniformMaps opts Studio into dual surface programs and checks textures
// uploaded before the first opted-in material is loaded.
const CookUniformMaps = false

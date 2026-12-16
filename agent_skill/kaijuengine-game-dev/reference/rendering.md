# Rendering (`src/rendering/`)

Vulkan-based, with a comprehensive caching layer.

## Architecture

```
GPUApplication
    └── GPUInstance
        └── GPUDevice
            ├── GPULogicalDevice
            │   └── SwapChain
            └── GPUPainter
                └── CommandBuffers
```

GPU abstraction files: `gpu_application.go` (Vulkan app instance), `gpu_device.go`
(logical device), `gpu_swap_chain.go` (framebuffer swapping), `gpu_physical_device.go`
(hardware detection), with platform-specific `gpu_*_vulkan.go` files.

## Caches

- **ShaderCache** — compiles and caches GLSL shaders
- **TextureCache** — loads and caches textures
- **MeshCache** — loads and caches meshes
- **MaterialCache** — manages materials
- **FontCache** — font rendering

## Drawing

- **Drawing** — one renderable: Material + Mesh + Transform + ShaderData
- **Drawings** — the queue of all drawings (`host.Drawings`)
- **RenderPass** — a single pass through the pipeline

### Creating a drawing

```go
// 1. Mesh from cache
mesh, ok := host.MeshCache().FindMesh(meshKey)
if !ok { return }

// 2. Material
mat, _ := host.MaterialCache().Material(assets.MaterialDefinitionBasic)

// 3. Material instance (with textures)
matInstance := mat.CreateInstance([]*rendering.Texture{texture})

// 4. Shader data matching the shader
sd := shader_data_registry.Create("basic")

// 5. Build and enqueue
draw := rendering.Drawing{
    Material:   matInstance,
    Mesh:       mesh,
    ShaderData: sd,
    Transform:  &entity.Transform, // links the drawing to the entity
    ViewCuller: &host.Cameras.Primary,
}
host.Drawings.AddDrawing(draw)
```

### Pre-built meshes (`src/rendering/mesh.go`)

```go
rendering.NewMeshSphere(cache, radius, widthSegments, heightSegments)
rendering.NewMeshCube(cache)
rendering.NewMeshPlane(cache) // Scale the entity to change dimensions
```

using UnrealBuildTool;

public class GalleryTools : ModuleRules
{
    public GalleryTools(ReadOnlyTargetRules Target) : base(Target)
    {
        PCHUsage = PCHUsageMode.UseExplicitOrSharedPCHs;
        PublicDependencyModuleNames.AddRange(new[] {
            "Core", "CoreUObject", "Engine", "Json", "ImageCore", "ImageWrapper",
            "Gallery", "UnrealEd", "AssetRegistry", "MeshDescription", "StaticMeshDescription",
            "MeshConversion", "MaterialEditor"
        });
    }
}

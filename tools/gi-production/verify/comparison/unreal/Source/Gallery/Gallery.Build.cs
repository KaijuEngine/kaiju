using UnrealBuildTool;

public class Gallery : ModuleRules
{
    public Gallery(ReadOnlyTargetRules Target) : base(Target)
    {
        PCHUsage = PCHUsageMode.UseExplicitOrSharedPCHs;
        PublicIncludePaths.Add(ModuleDirectory);
        PublicDependencyModuleNames.AddRange(new[] {
            "Core", "CoreUObject", "Engine", "Json", "ImageCore", "ImageWrapper", "RHI", "RenderCore", "Renderer"
        });
    }
}

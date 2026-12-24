using UnrealBuildTool;

public class AfterlightEditorTarget : TargetRules
{
    public AfterlightEditorTarget(TargetInfo Target) : base(Target)
    {
        Type = TargetType.Editor;
        DefaultBuildSettings = BuildSettingsVersion.Latest;
        IncludeOrderVersion = EngineIncludeOrderVersion.Latest;
        ExtraModuleNames.Add("Gallery");
        ExtraModuleNames.Add("GalleryTools");
    }
}

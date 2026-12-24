using UnrealBuildTool;

public class AfterlightTarget : TargetRules
{
    public AfterlightTarget(TargetInfo Target) : base(Target)
    {
        Type = TargetType.Game;
        DefaultBuildSettings = BuildSettingsVersion.Latest;
        IncludeOrderVersion = EngineIncludeOrderVersion.Latest;
        ExtraModuleNames.Add("Gallery");
    }
}

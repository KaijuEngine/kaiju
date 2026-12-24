#include "GalleryMode.h"
#include "GalleryInput.h"
#include "GalleryLinear.h"
#include "Camera/CameraActor.h"
#include "Camera/CameraComponent.h"
#include "Components/PointLightComponent.h"
#include "Engine/PointLight.h"
#include "Engine/GameViewportClient.h"
#include "EngineUtils.h"
#include "GameFramework/PlayerController.h"
#include "HAL/FileManager.h"
#include "ImageUtils.h"
#include "Misc/CommandLine.h"
#include "Misc/Parse.h"
#include "UnrealClient.h"

IMPLEMENT_PRIMARY_GAME_MODULE(FDefaultGameModuleImpl, Gallery, "Gallery");

AGalleryMode::AGalleryMode()
{
    DefaultPawnClass = nullptr;
    PrimaryActorTick.bCanEverTick = true;
    PrimaryActorTick.bStartWithTickEnabled = true;
    PrimaryActorTick.TickGroup = TG_PrePhysics;
}

void AGalleryMode::BeginPlay()
{
    Super::BeginPlay();
    const TCHAR* Cmd = FCommandLine::Get();
    Route = TEXT("tour");
    FParse::Value(Cmd, TEXT("GalleryRoute="), Route);
    FParse::Value(Cmd, TEXT("GalleryCapture="), Capture);
    FParse::Value(Cmd, TEXT("GalleryMeasure="), Measure);
    Sparse = FParse::Param(Cmd, TEXT("GallerySparse"));
    if ((!Measure.IsEmpty() && !Capture.IsEmpty()) ||
        (Route != TEXT("door") && Route != TEXT("tour") && Route != TEXT("idle")))
        UE_LOG(LogTemp, Fatal, TEXT("Invalid Gallery options"));
    for (TActorIterator<AActor> It(GetWorld()); It; ++It)
    {
        if (It->ActorHasTag(TEXT("Visitor"))) Camera = CastChecked<ACameraActor>(*It);
        if (It->ActorHasTag(TEXT("TrackLamp"))) Light = CastChecked<APointLight>(*It);
        if (It->ActorHasTag(TEXT("Partition"))) Door = *It;
    }
    if (!Light || !Camera || !Door) UE_LOG(LogTemp, Fatal, TEXT("Missing Gallery rig"));
    Closed = Door->GetActorLocation();
    const bool Off = FParse::Param(Cmd, TEXT("GalleryOff"));
    auto& PP = Camera->GetCameraComponent()->PostProcessSettings;
    PP.bOverride_DynamicGlobalIlluminationMethod = true;
    PP.DynamicGlobalIlluminationMethod = Off ? EDynamicGlobalIlluminationMethod::None : EDynamicGlobalIlluminationMethod::Lumen;
    GetWorld()->GetFirstPlayerController()->SetViewTarget(Camera);
    using namespace GalleryInput;
    const auto Scene = Read();
    for (const auto& Item : Scene->GetArrayField(TEXT("frames")))
    {
        const auto& F = Item->AsObject();
        const FVector R = Triple(F, TEXT("rotation")) * (UE_PI / 180.0);
        const FVector V(-FMath::Sin(R.Y), FMath::Sin(R.X)*FMath::Cos(R.Y), -FMath::Cos(R.X)*FMath::Cos(R.Y));
        Poses.Add(FPose{Position(F, TEXT("position")), Position(F, TEXT("lamp")), Map(V).Rotation(),
                        float(F->GetNumberField(TEXT("power")))});
    }
    if (!Capture.IsEmpty())
    {
        if (IFileManager::Get().DirectoryExists(*Capture) || !IFileManager::Get().MakeDirectory(*Capture, true))
            UE_LOG(LogTemp, Fatal, TEXT("Fresh capture directory required"));
        if (FParse::Param(Cmd, TEXT("GalleryLinear")))
        {
            if (Sparse || Route == TEXT("idle")) UE_LOG(LogTemp, Fatal, TEXT("Bad calibration options"));
            Linear = FSceneViewExtensions::NewExtension<FGalleryLinear>(Capture);
            if (FParse::Param(Cmd, TEXT("GalleryNoShadow")))
                Light->GetLightComponent()->SetCastShadows(false);
            UE_LOG(LogTemp, Display, TEXT("Afterlight calibrated shadows=%d"), int(Light->GetLightComponent()->CastShadows));
        }
        UGameViewportClient::OnScreenshotCaptured().AddUObject(this, &AGalleryMode::Receive);
    }
    Clocks.Reserve(121);
    UE_LOG(LogTemp, Display, TEXT("Afterlight start route=%s lumen=%d poses=%d"), *Route, !Off, Poses.Num());
}

void AGalleryMode::Tick(float DeltaSeconds)
{
    Super::Tick(DeltaSeconds);
    if (!Camera) return;
    if (Pending) UE_LOG(LogTemp, Fatal, TEXT("Missed capture %d"), Pending);
    const bool Fixed = !Capture.IsEmpty() || !Measure.IsEmpty();
    const int32 TickNo = ++Frame;
    const int32 End = Route == TEXT("door") ? 160 : Route == TEXT("idle") ? 90 : 372;
    if (!Measure.IsEmpty() && TickNo >= 34 && TickNo <= 154)
        Clocks.Add(FPlatformTime::Seconds());
    if ((!Capture.IsEmpty() && TickNo > End) || (!Measure.IsEmpty() && TickNo == 170))
    {
        if (Linear) FlushRenderingCommands();
        if (!Measure.IsEmpty())
        {
            FString Csv = TEXT("tick,host_ms\n");
            for (int32 I = 1; I < Clocks.Num(); ++I)
                Csv += FString::Printf(TEXT("%d,%.9f\n"), I + 33, 1000.0 * (Clocks[I] - Clocks[I-1]));
            if (Clocks.Num() != 121 || !FFileHelper::SaveStringToFile(Csv, *Measure, FFileHelper::EEncodingOptions::ForceUTF8WithoutBOM))
                UE_LOG(LogTemp, Fatal, TEXT("Invalid interval record"));
        }
        UE_LOG(LogTemp, Display, TEXT("Afterlight complete tick=%d"), TickNo-1);
        FPlatformMisc::RequestExit(false);
        return;
    }
    const int32 T = Fixed ? Frame-1 : int32(Elapsed * 30.0);
    Elapsed += DeltaSeconds;
    const FPose& P = Poses[Route == TEXT("tour") ? T % 360 : 0];
    const bool IsDoor = Route == TEXT("door");
    Camera->SetActorLocationAndRotation(IsDoor ? FVector(-260,570,155) : P.Eye, P.Rotation);
    Light->SetActorLocation(P.Lamp);
    Light->GetLightComponent()->SetIntensity(P.Power);
    if (IsDoor) Door->SetActorLocation(Closed + FVector(0,0,1000 * ((T / 40) % 2)));
    if (Linear)
    {
        static const TArray<int32> Ticks{10,40,41,44,60,80,81,84,120,121,160,221,325,328,360,361,372};
        Linear->Select(Ticks.Contains(TickNo) ? TickNo : 0);
        return;
    }
    if (Capture.IsEmpty() || TickNo < 10) return;
    if (Sparse)
    {
        static const TArray<int32> TourTicks{10,133,177,221,324,325,360,361,372};
        static const TArray<int32> DoorTicks{10,41,81,121,160};
        if (!(IsDoor ? DoorTicks : TourTicks).Contains(TickNo)) return;
    }
    Pending = TickNo;
    FScreenshotRequest::RequestScreenshot(false);
}

void AGalleryMode::Receive(int32 Width, int32 Height, const TArray<FColor>& Colors)
{
    const FString Name = Capture / FString::Printf(TEXT("%03d.png"), Pending);
    if (!Pending || Width != 1280 || Height != 720 ||
        !FImageUtils::SaveImageByExtension(*Name, FImageView(Colors.GetData(), Width, Height)))
        UE_LOG(LogTemp, Fatal, TEXT("Bad screenshot at %d (%d x %d)"), Pending, Width, Height);
    Pending = 0;
}

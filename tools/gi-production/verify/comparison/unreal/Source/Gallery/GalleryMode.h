#pragma once

#include "CoreMinimal.h"
#include "GameFramework/GameModeBase.h"
#include "GalleryMode.generated.h"

class ACameraActor;
class APointLight;

UCLASS()
class GALLERY_API AGalleryMode : public AGameModeBase
{
    GENERATED_BODY()
public:
    AGalleryMode();
    virtual void BeginPlay() override;
    virtual void Tick(float DeltaSeconds) override;

private:
    struct FPose
    {
        FVector Eye, Lamp;
        FRotator Rotation;
        float Power;
    };
    TSharedPtr<class FGalleryLinear, ESPMode::ThreadSafe> Linear;
    TArray<FPose> Poses;
    UPROPERTY() TObjectPtr<ACameraActor> Camera;
    UPROPERTY() TObjectPtr<APointLight> Light;
    UPROPERTY() TObjectPtr<AActor> Door;
    FVector Closed;
    FString Capture, Measure, Route;
    TArray<double> Clocks;
    int32 Frame = 0;
    int32 Pending = 0;
    bool Sparse = false;
    double Elapsed = 0;
    void Receive(int32 Width, int32 Height, const TArray<FColor>& Colors);
};

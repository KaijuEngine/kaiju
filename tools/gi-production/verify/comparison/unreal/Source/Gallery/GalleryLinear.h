#pragma once

#include "SceneViewExtension.h"
#include "SceneManagement.h"
#include "PostProcess/PostProcessMaterialInputs.h"
#include "RenderGraphUtils.h"

// Optional calibration. This object never exists in the timed player.
class FGalleryLinear final : public FSceneViewExtensionBase
{
    FString Folder;
    int32 RenderTick = 0;
public:
    FGalleryLinear(const FAutoRegister& Registration, const FString& Path)
        : FSceneViewExtensionBase(Registration), Folder(Path) {}

    void Select(int32 Tick)
    {
        // Ordered before the corresponding game view. No frame-counter offset.
        ENQUEUE_RENDER_COMMAND(SelectGalleryTick)([Self = SharedThis(this), Tick](FRHICommandListImmediate&) {
            Self->RenderTick = Tick;
        });
    }

    void SubscribeToPostProcessingPass(EPostProcessingPass Pass, const FSceneView& View,
        FPostProcessingPassDelegateArray& Callbacks, bool Enabled) override
    {
        if (Pass == EPostProcessingPass::BeforeDOF && RenderTick != 0 && View.bIsGameView)
            Callbacks.Add(FPostProcessingPassDelegate::CreateRaw(this, &FGalleryLinear::Read));
    }

    FScreenPassTexture Read(FRDGBuilder& Graph, const FSceneView& View, const FPostProcessMaterialInputs& Inputs)
    {
        const FScreenPassTexture Color = Inputs.ReturnUntouchedSceneColorForPostProcessing(Graph);
        FRDGTextureRef Texture = Color.Texture;
        const FIntRect Rect = Color.ViewRect;
        const int32 Tick = RenderTick;
        RenderTick = 0; // The exit frame also renders after the final game tick.
        const float Exposure = View.State ? View.State->GetPreExposure() : -1.f;
        const int32 Method = int32(View.FinalPostProcessSettings.DynamicGlobalIlluminationMethod);
        if (Texture->Desc.Format != PF_FloatRGBA || Rect.Width()!=1280 || Rect.Height()!=720 ||
            !FMath::IsNearlyEqual(Exposure,1.f,.00001f))
            UE_LOG(LogTemp, Fatal, TEXT("Unsupported plane %d %dx%d exposure=%.8f"), int(Texture->Desc.Format), Rect.Width(), Rect.Height(), Exposure);
        const FString Path = Folder / FString::Printf(TEXT("%03d.rgba16"), Tick);
        const FVector Eye = View.ViewLocation;
        AddReadbackTexturePass(Graph, RDG_EVENT_NAME("GalleryLinear"), Texture,
            [Texture,Rect,Tick,Exposure,Method,Path,Eye](FRHICommandListImmediate& Cmd)
            {
                TArray<FFloat16Color> Plane;
                Cmd.ReadSurfaceFloatData(Texture->GetRHI(), Rect, Plane, CubeFace_PosX, 0, 0);
                static_assert(sizeof(FFloat16Color) == 8);
                if (Plane.Num() != 1280 * 720 ||
                    !FFileHelper::SaveArrayToFile(TArrayView<const uint8>(reinterpret_cast<const uint8*>(Plane.GetData()), Plane.Num()*8), *Path))
                    UE_LOG(LogTemp, Fatal, TEXT("Gallery plane failed %d"), Tick);
                UE_LOG(LogTemp, Display, TEXT("Afterlight linear tick=%d method=%d exposure=%.8f eye=%.5f,%.5f,%.5f"),
                    Tick, Method, Exposure, Eye.X, Eye.Y, Eye.Z);
            });
        return Color;
    }
};

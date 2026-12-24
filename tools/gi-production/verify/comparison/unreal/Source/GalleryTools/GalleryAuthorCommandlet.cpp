#include "GalleryAuthorCommandlet.h"

#include "AssetCompilingManager.h"
#include "AssetRegistry/AssetRegistryModule.h"
#include "Camera/CameraActor.h"
#include "Camera/CameraComponent.h"
#include "Components/PointLightComponent.h"
#include "Components/StaticMeshComponent.h"
#include "Editor.h"
#include "EngineUtils.h"
#include "Engine/PointLight.h"
#include "Engine/StaticMeshActor.h"
#include "Engine/StaticMesh.h"
#include "Engine/Texture2D.h"
#include "FileHelpers.h"
#include "GalleryInput.h"
#include "ImageUtils.h"
#include "MaterialEditingLibrary.h"
#include "Materials/Material.h"
#include "Materials/MaterialExpressionMultiply.h"
#include "Materials/MaterialExpressionScalarParameter.h"
#include "Materials/MaterialExpressionTextureSampleParameter2D.h"
#include "Materials/MaterialExpressionVectorParameter.h"
#include "MeshDescription.h"
#include "StaticMeshAttributes.h"
#include "UObject/SavePackage.h"

IMPLEMENT_MODULE(FDefaultModuleImpl, GalleryTools);

namespace
{
using namespace GalleryInput;

template<class T>
T* Asset(const FString& Name)
{
    const FString Long = TEXT("/Game/Gallery/") + Name;
    if (FPackageName::DoesPackageExist(Long))
        UE_LOG(LogTemp, Fatal, TEXT("Refusing existing asset %s"), *Long);
    return NewObject<T>(CreatePackage(*Long), FName(*Name), RF_Public | RF_Standalone);
}

void Save(UObject* Object)
{
    UPackage* Package = Object->GetOutermost();
    FAssetRegistryModule::AssetCreated(Object);
    Package->MarkPackageDirty();
    const FString File = FPackageName::LongPackageNameToFilename(Package->GetName(), FPackageName::GetAssetPackageExtension());
    FSavePackageArgs Args;
    Args.TopLevelFlags = RF_Public | RF_Standalone;
    if (!UPackage::SavePackage(Package, Object, *File, Args))
        UE_LOG(LogTemp, Fatal, TEXT("Cannot save %s"), *File);
}

UTexture2D* Stone()
{
    FImage Image;
    if (!FImageUtils::LoadImage(*(FPaths::ProjectContentDir() / TEXT("Inputs/Stone.png")), Image))
        UE_LOG(LogTemp, Fatal, TEXT("Missing Stone"));
    Image.ChangeFormat(ERawImageFormat::BGRA8, EGammaSpace::sRGB);
    auto Texture = Asset<UTexture2D>(TEXT("T_Stone"));
    Texture->Source.Init(Image.SizeX, Image.SizeY, 1, 1, TSF_BGRA8, Image.RawData.GetData());
    Texture->SRGB = true;
    Texture->PostEditChange();
    Save(Texture);
    return Texture;
}

template<class T>
T* Node(UMaterial* M, int32 X, int32 Y)
{
    return CastChecked<T>(UMaterialEditingLibrary::CreateMaterialExpression(M, T::StaticClass(), X, Y));
}

UMaterial* Finish(const FRecord& Row, UTexture2D* Texture)
{
    const FString Name = Row->GetStringField(TEXT("name"));
    auto M = Asset<UMaterial>(TEXT("M_") + Name);
    auto Base = Node<UMaterialExpressionVectorParameter>(M, -700, -300);
    Base->ParameterName = TEXT("Tint");
    const FVector V = Triple(Row, TEXT("tint"));
    Base->DefaultValue = FLinearColor(V.X, V.Y, V.Z);
    UMaterialExpression* Color = Base;
    if (Name == TEXT("Limestone"))
    {
        auto MapNode = Node<UMaterialExpressionTextureSampleParameter2D>(M, -700, -50);
        MapNode->ParameterName = TEXT("Stone");
        MapNode->Texture = Texture;
        auto Mul = Node<UMaterialExpressionMultiply>(M, -320, -200);
        Mul->A.Connect(0, Base);
        Mul->B.Connect(0, MapNode);
        Color = Mul;
    }
    auto Scalar = [M, &Row](const TCHAR* Param, int32 Y, EMaterialProperty Property)
    {
        auto N = Node<UMaterialExpressionScalarParameter>(M, -300, Y);
        N->ParameterName = Param;
        N->DefaultValue = Row->GetNumberField(Param);
        if (!UMaterialEditingLibrary::ConnectMaterialProperty(N, TEXT(""), Property))
            UE_LOG(LogTemp, Fatal, TEXT("Cannot connect %s"), Param);
    };
    Scalar(TEXT("roughness"), 250, MP_Roughness);
    Scalar(TEXT("metallic"), 80, MP_Metallic);
    if (!UMaterialEditingLibrary::ConnectMaterialProperty(Color, TEXT(""), MP_BaseColor))
        UE_LOG(LogTemp, Fatal, TEXT("Cannot connect base color"));
    UMaterialEditingLibrary::RecompileMaterial(M);
    Save(M);
    return M;
}

UStaticMesh* Part(const FRecord& Row, UMaterial* M)
{
    auto Mesh = Asset<UStaticMesh>(TEXT("SM_") + Row->GetStringField(TEXT("name")));
    Mesh->InitResources();
    Mesh->GetStaticMaterials().Add(FStaticMaterial(M, TEXT("Finish"), TEXT("Finish")));
    auto& Model = Mesh->AddSourceModel();
    Model.BuildSettings.bRecomputeNormals = false;
    Model.BuildSettings.bRecomputeTangents = true;
    Model.BuildSettings.bGenerateLightmapUVs = false;
    Model.BuildSettings.bUseFullPrecisionUVs = true;
    FMeshDescription Desc;
    FStaticMeshAttributes Attr(Desc);
    Attr.Register();
    auto UV = Attr.GetVertexInstanceUVs();
    UV.SetNumChannels(1);
    const auto Group = Desc.CreatePolygonGroup();
    Attr.GetPolygonGroupMaterialSlotNames()[Group] = TEXT("Finish");
    TArray<FVertexID> IDs;
    const auto& Vertices = Row->GetArrayField(TEXT("vertices"));
    for (const auto& Item : Vertices)
    {
        const auto ID = Desc.CreateVertex();
        IDs.Add(ID);
        Attr.GetVertexPositions()[ID] = FVector3f(Position(Item->AsObject(), TEXT("p")));
    }
    const auto& Indices = Row->GetArrayField(TEXT("indices"));
    if (IDs.Num() != 24 || Indices.Num() != 36) UE_LOG(LogTemp, Fatal, TEXT("Unexpected topology"));
    for (int32 I = 0; I < Indices.Num(); I += 3)
    {
        TArray<FVertexInstanceID> Corners;
        for (int32 K = 0; K < 3; ++K)
        {
            const int32 Index = int32(Indices[I+K]->AsNumber());
            const auto& V = Vertices[Index]->AsObject();
            const auto& ST = V->GetArrayField(TEXT("uv"));
            const auto Instance = Desc.CreateVertexInstance(IDs[Index]);
            Attr.GetVertexInstanceNormals()[Instance] = FVector3f(Map(Triple(V, TEXT("n"))));
            UV.Set(Instance, 0, FVector2f(ST[0]->AsNumber(), ST[1]->AsNumber()));
            Corners.Add(Instance);
        }
        Desc.CreatePolygon(Group, Corners);
    }
    Mesh->CreateMeshDescription(0, MoveTemp(Desc));
    Mesh->CommitMeshDescription(0);
    Mesh->Build(false);
    FAssetCompilingManager::Get().FinishAllCompilation();
    Save(Mesh);
    return Mesh;
}
}

UGalleryAuthorCommandlet::UGalleryAuthorCommandlet()
{
    IsClient = false;
    IsServer = false;
    IsEditor = true;
    LogToConsole = true;
}


// Verify serialized data after reopening in a separate editor process.
// This checks the source mesh as saved, before the renderer builds distance fields.
static int32 VerifyGallery()
{
    using namespace GalleryInput;
    auto Fail = [](const FString& Name) {
        UE_LOG(LogTemp, Error, TEXT("Gallery mismatch %s"), *Name);
        return 5;
    };
    auto World = UEditorLoadingAndSavingUtils::LoadMap(
        FPaths::ProjectContentDir() / TEXT("Gallery/Afterlight.umap"));
    if (!World) return Fail(TEXT("Afterlight"));
    auto Doc = Read();
    TMap<FName, AActor*> Actors;
    for (TActorIterator<AActor> It(World); It; ++It)
    {
        for (FName Tag : It->Tags)
        {
            if (Actors.Contains(Tag)) return Fail(Tag.ToString());
            Actors.Add(Tag, *It);
        }
    }
    auto Cam = Cast<ACameraActor>(Actors.FindRef(TEXT("Visitor")));
    auto Light = Cast<APointLight>(Actors.FindRef(TEXT("TrackLamp")));
    if (!Cam || !Light || Actors.Num() != 25 ||
        !Cam->GetActorLocation().Equals(FVector(-350,0,155),.001) ||
        !FMath::IsNearlyEqual(Cam->GetCameraComponent()->FieldOfView,91.4928445f,1.e-4f) ||
        !Light->GetActorLocation().Equals(FVector(-210,-300,235),.001))
        return Fail(TEXT("rig"));
    TMap<FString, UMaterial*> Mats;
    using Edit = UMaterialEditingLibrary;
    for (const auto& Item : Doc->GetArrayField(TEXT("finishes")))
    {
        auto F = Item->AsObject();
        FString Name = F->GetStringField(TEXT("name"));
        auto M = LoadObject<UMaterial>(nullptr, *(TEXT("/Game/Gallery/M_")+Name+TEXT(".M_")+Name));
        if (!M) return Fail(Name);
        FVector RGB = Triple(F, TEXT("tint"));
        if (!Edit::GetMaterialDefaultVectorParameterValue(M, TEXT("Tint")).Equals(FLinearColor(RGB.X, RGB.Y, RGB.Z), .00001f))
            return Fail(Name + TEXT(" tint"));
        for (const TCHAR* K : {TEXT("roughness"), TEXT("metallic")})
            if (FMath::Abs(double(Edit::GetMaterialDefaultScalarParameterValue(M, K)) - F->GetNumberField(K)) > .00001)
                return Fail(Name+K);
        for (auto Pin : {MP_BaseColor, MP_Roughness, MP_Metallic})
            if (!Edit::GetMaterialPropertyInputNode(M, Pin)) return Fail(Name+TEXT(" pin"));
        if (Name == TEXT("Limestone"))
        {
            auto T = Edit::GetMaterialDefaultTextureParameterValue(M, TEXT("Stone"));
            if (!T || T->GetName() != TEXT("T_Stone")) return Fail(TEXT("Stone"));
        }
        Mats.Add(Name, M);
    }
    int32 Triangles = 0;
    for (const auto& Item : Doc->GetArrayField(TEXT("objects")))
    {
        const auto& Row = Item->AsObject();
        const FString Name = Row->GetStringField(TEXT("name"));
        auto A = Cast<AStaticMeshActor>(Actors.FindRef(FName(*Name)));
        if (!A || !A->GetActorLocation().Equals(Position(Row, TEXT("position")), .001) ||
            !A->GetActorScale3D().Equals(FVector::OneVector) || !A->GetActorRotation().IsNearlyZero())
            return Fail(Name+TEXT(" transform"));
        auto Comp = A->GetStaticMeshComponent();
        auto Mesh = Comp->GetStaticMesh();
        if (!Mesh || Mesh->GetName() != TEXT("SM_")+Name ||
            Comp->GetMaterial(0) != Mats.FindChecked(Row->GetStringField(TEXT("finish"))) ||
            (Comp->Mobility == EComponentMobility::Movable) != (Name == TEXT("Partition")))
            return Fail(Name+TEXT(" binding"));
        const auto* D = Mesh->GetMeshDescription(0);
        if (!D || D->Triangles().Num() != 12 || D->Vertices().Num() != 24) return Fail(Name+TEXT(" topology"));
        const FStaticMeshConstAttributes Attr(*D);
        const auto& Verts = Row->GetArrayField(TEXT("vertices"));
        const auto& Indices = Row->GetArrayField(TEXT("indices"));
        for (auto Tri : D->Triangles().GetElementIDs())
        {
            const auto Corners = D->GetTriangleVertexInstances(Tri);
            for (int32 J = 0; J < 3; ++J)
            {
                const auto Instance = Corners[J];
                const int32 Id = int32(Indices[3*Tri.GetValue()+J]->AsNumber());
                const auto& V = Verts[Id]->AsObject();
                const auto& UV = V->GetArrayField(TEXT("uv"));
                const FVector2f ST(UV[0]->AsNumber(), UV[1]->AsNumber());
                if (!Attr.GetVertexPositions()[D->GetVertexInstanceVertex(Instance)].Equals(FVector3f(Position(V,TEXT("p"))), .0001f)
                    || !Attr.GetVertexInstanceNormals()[Instance].Equals(FVector3f(Map(Triple(V,TEXT("n")))), .00001f)
                    || !Attr.GetVertexInstanceUVs().Get(Instance,0).Equals(ST,.00001f))
                    return Fail(Name+TEXT(" mesh data"));
            }
            ++Triangles;
        }
    }
    UE_LOG(LogTemp, Display, TEXT("Afterlight verified %d actors %d finishes %d triangles"), Actors.Num(), Mats.Num(), Triangles);
    return 0;
}

int32 UGalleryAuthorCommandlet::Main(const FString& Params)
{
    using namespace GalleryInput;
    if (FParse::Param(*Params, TEXT("VerifyGallery"))) return VerifyGallery();
    if (FPackageName::DoesPackageExist(TEXT("/Game/Gallery/Afterlight"))) return 2;
    auto* World = UEditorLoadingAndSavingUtils::NewBlankMap(false);
    if (!World) return 3;
    auto Scene = Read();
    auto Texture = Stone();
    TMap<FString, UMaterial*> Finishes;
    for (const auto& F : Scene->GetArrayField(TEXT("finishes")))
        Finishes.Add(F->AsObject()->GetStringField(TEXT("name")), Finish(F->AsObject(), Texture));
    for (const auto& Obj : Scene->GetArrayField(TEXT("objects")))
    {
        const auto& Row = Obj->AsObject();
        const FString Name = Row->GetStringField(TEXT("name"));
        auto Mesh = Part(Row, Finishes.FindChecked(Row->GetStringField(TEXT("finish"))));
        auto A = World->SpawnActor<AStaticMeshActor>();
        A->SetActorLabel(Name);
        A->Tags.Add(FName(*Name));
        auto Comp = A->GetStaticMeshComponent();
        Comp->SetMobility(EComponentMobility::Movable);
        Comp->SetStaticMesh(Mesh);
        A->SetActorLocation(Position(Row, TEXT("position")));
        if (Name != TEXT("Partition")) Comp->SetMobility(EComponentMobility::Static);
    }
    auto Camera = World->SpawnActor<ACameraActor>();
    Camera->SetActorLabel(TEXT("Visitor"));
    Camera->Tags.Add(TEXT("Visitor"));
    Camera->SetActorLocationAndRotation(FVector(-350, 0, 155), FRotator(-8,0,0));
    auto View = Camera->GetCameraComponent();
    View->SetFieldOfView(91.4928445f);
    View->SetAspectRatio(16.f/9.f);
    View->SetConstraintAspectRatio(true);
    auto& PP = View->PostProcessSettings;
    PP.bOverride_AutoExposureMethod = true;
    PP.AutoExposureMethod = AEM_Manual;
    PP.bOverride_AutoExposureApplyPhysicalCameraExposure = true;
    PP.AutoExposureApplyPhysicalCameraExposure = false;
    PP.bOverride_AutoExposureBias = true;
    PP.AutoExposureBias = 0;
    PP.bOverride_VignetteIntensity = true;
    PP.VignetteIntensity = 0;
    auto Lamp = World->SpawnActor<APointLight>();
    Lamp->SetActorLabel(TEXT("Track lamp"));
    Lamp->Tags.Add(TEXT("TrackLamp"));
    auto Point = CastChecked<UPointLightComponent>(Lamp->GetLightComponent());
    Point->SetMobility(EComponentMobility::Movable);
    Point->SetIntensityUnits(ELightUnits::Candelas);
    Point->SetIntensity(12);
    Point->SetAttenuationRadius(10000);
    Lamp->SetActorLocation(FVector(-210,-300,235));
    FAssetCompilingManager::Get().FinishAllCompilation();
    if (!UEditorLoadingAndSavingUtils::SaveMap(World, TEXT("/Game/Gallery/Afterlight"))) return 4;
    UE_LOG(LogTemp, Display, TEXT("Afterlight saved 23 parts, 4 finishes, 1 lamp, 1 visitor"));
    return 0;
}

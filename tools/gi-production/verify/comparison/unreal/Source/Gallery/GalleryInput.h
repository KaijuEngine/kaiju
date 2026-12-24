#pragma once
#include "CoreMinimal.h"
#include "Dom/JsonObject.h"
#include "Serialization/JsonReader.h"
#include "Serialization/JsonSerializer.h"
#include "Misc/FileHelper.h"
#include "Misc/Paths.h"

namespace GalleryInput
{
    using FRecord = TSharedPtr<FJsonObject>;

    inline FRecord Read()
    {
        FString Text;
        FRecord Doc;
        if (!FFileHelper::LoadFileToString(Text, *(FPaths::ProjectContentDir() / TEXT("Inputs/Gallery.txt"))) ||
            !FJsonSerializer::Deserialize(TJsonReaderFactory<>::Create(Text), Doc) ||
            Doc->GetArrayField(TEXT("frames")).Num() != 360 ||
            Doc->GetArrayField(TEXT("objects")).Num() != 23 ||
            Doc->GetArrayField(TEXT("finishes")).Num() != 4)
        {
            UE_LOG(LogTemp, Fatal, TEXT("Invalid Gallery data"));
        }
        return Doc;
    }

    inline FVector Triple(const FRecord& Row, const TCHAR* Field)
    {
        const auto& A = Row->GetArrayField(Field);
        return FVector(A[0]->AsNumber(), A[1]->AsNumber(), A[2]->AsNumber());
    }

    inline FVector Map(const FVector& V)
    {
        return FVector(-V.Z, V.X, V.Y);
    }

    inline FVector Position(const FRecord& Row, const TCHAR* Field)
    {
        return Map(Triple(Row, Field)) * 100.0;
    }
}

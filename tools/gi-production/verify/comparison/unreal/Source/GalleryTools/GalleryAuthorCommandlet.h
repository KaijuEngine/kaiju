#pragma once
#include "CoreMinimal.h"
#include "Commandlets/Commandlet.h"
#include "GalleryAuthorCommandlet.generated.h"

UCLASS()
class UGalleryAuthorCommandlet : public UCommandlet
{
    GENERATED_BODY()
public:
    UGalleryAuthorCommandlet();
    virtual int32 Main(const FString& Params) override;
};

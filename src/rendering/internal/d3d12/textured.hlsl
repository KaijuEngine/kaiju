// Copyright (c) 2015-present Brent Farris. MIT License.
// Single opaque texture pipeline. Rebuild with go generate in this directory.
#define TexturedRoot \
    "RootFlags(ALLOW_INPUT_ASSEMBLER_INPUT_LAYOUT)," \
    "RootConstants(num32BitConstants=25, b0)," \
    "DescriptorTable(SRV(t0), visibility=SHADER_VISIBILITY_PIXEL)," \
    "StaticSampler(s0, filter=FILTER_MIN_MAG_MIP_LINEAR, visibility=SHADER_VISIBILITY_PIXEL)," \
    "StaticSampler(s1, filter=FILTER_MIN_MAG_MIP_POINT, visibility=SHADER_VISIBILITY_PIXEL)"

cbuffer Draw : register(b0) {
    column_major float4x4 mvp;
    float4 tint;
    float4 uvs;
    uint nearest;
};
Texture2D<float4> image : register(t0);
SamplerState linearSampler : register(s0);
SamplerState pointSampler : register(s1);

struct Varyings {
    float4 position : SV_Position;
    float2 uv : TEXCOORD;
    float4 color : COLOR;
};

[RootSignature(TexturedRoot)]
Varyings vertexMain(float3 position : POSITION, float2 uv : TEXCOORD, float4 color : COLOR) {
    Varyings output;
    output.position = mul(mvp, float4(position, 1.0));
    // Kaiju projections target Vulkan's downward-positive viewport.
    output.position.y = -output.position.y;
    // Match writeTexCoords in kaiju.glsl, including the atlas Y convention.
    output.uv = uv * uvs.zw + float2(uvs.x, (1.0 - uvs.w) - uvs.y);
    output.color = color * tint;
    return output;
}

float4 pixelMain(Varyings input) : SV_Target {
    float4 color = nearest
        ? image.Sample(pointSampler, input.uv)
        : image.Sample(linearSampler, input.uv);
    color *= input.color;
    clip(color.a - 0.999);
    return color;
}

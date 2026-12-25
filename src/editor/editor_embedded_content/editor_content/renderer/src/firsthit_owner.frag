// Copyright (c) 2015-present Brent Farris. MIT License.
#version 450

layout(location = 0) flat in uint owner;
layout(location = 0) out uint face;

void main() {
    face = owner;
}

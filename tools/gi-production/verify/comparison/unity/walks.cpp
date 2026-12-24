// Independent U5 Lambertian walks. Binary records are decoded by walks.py.
#include <algorithm>
#include <array>
#include <cmath>
#include <cstdint>
#include <fstream>
#include <iostream>
#include <stdexcept>
#include <string>

namespace {
constexpr double pi = 3.1415926535897932384626433832795;
constexpr int objects = 23, batches = 16, paths = 8 * 16;
constexpr double eps = 1e-10;
using Vec = std::array<double, 3>;
using Profile = std::array<Vec, 4>;

void require(bool ok, const char* error) {
    if (!ok) throw std::runtime_error(error);
}

struct Random {
    std::uint64_t state;
    static std::uint64_t mix(std::uint64_t n) {
        n = (n ^ (n >> 30)) * 0xbf58476d1ce4e5b9ULL;
        n = (n ^ (n >> 27)) * 0x94d049bb133111ebULL;
        return n ^ (n >> 31);
    }
    double unit() {
        state += 0x9e3779b97f4a7c15ULL;
        return (double(mix(state) >> 12) + .5) * 0x1p-52;
    }
};

struct Box {
    Vec lo, hi, rho;
    bool textured;
};

struct Hit {
    int object = -1, axis = -1;
    double sign = 0, depth = 0;
};

struct World {
    Vec lamp;
    double power;
    int count;
    std::array<Box, objects> boxes;
    std::array<unsigned char, 128 * 128> stone;
    std::uint64_t segments = 0, shadows = 0, sources = 0, stopped = 0;

    // All geometry is opaque, convex and axis aligned. An outward ray
    // cannot return to its departure box without hitting another one.
    template<bool shadow>
    Hit trace(const Vec& p, const Vec& d, int skip) const {
        Hit hit;
        hit.depth = shadow ? 1.0 - eps : 1e30;
        Vec inv;
        for (int k = 0; k < 3; k++) inv[k] = d[k] == 0 ? 1e300 : 1.0 / d[k];
        for (int m = 0; m < count; m++) {
            if (m == skip) continue;
            const Box& b = boxes[m];
            Vec near;
            double far = hit.depth;
            for (int k = 0; k < 3; k++) {
                const double a = (b.lo[k] - p[k]) * inv[k], z = (b.hi[k] - p[k]) * inv[k];
                near[k] = std::min(a, z);
                far = std::min(far, std::max(a, z));
            }
            const double t = std::max(near[0], std::max(near[1], near[2]));
            if (far <= eps || far <= t) continue;
            hit.object = m;
            if (shadow) return hit;
            hit.axis = t == near[0] ? 0 : (t == near[1] ? 1 : 2);
            hit.sign = d[hit.axis] > 0 ? -1 : 1;
            hit.depth = t;
        }
        return hit;
    }

    double texture(double u, double v) const {
        const double x = 128 * u - .5, y = 128 * v - .5;
        const int i = int(std::floor(x)), j = int(std::floor(y));
        auto pixel = [&](int a, int b) { return double(stone[(a & 127) + 128 * (b & 127)]); };
        const double a = x - i, b = y - j;
        const double s = ((1-b) * ((1-a)*pixel(i,j) + a*pixel(i+1,j)) +
                             b * ((1-a)*pixel(i,j+1) + a*pixel(i+1,j+1))) / 255;
        return s <= .04045 ? s / 12.92 : std::pow((s + .055) / 1.055, 2.4);
    }

    Vec reflectance(const Vec& p, const Hit& hit) const {
        const auto& b = boxes[hit.object];
        if (!b.textured) return b.rho;
        const int i = (hit.axis + 1) % 3, j = (hit.axis + 2) % 3;
        const double t = texture(hit.sign < 0 ? b.hi[i]-p[i] : p[i]-b.lo[i], p[j]-b.lo[j]);
        return {t * b.rho[0], t * b.rho[1], t * b.rho[2]};
    }

    // Direct at the camera hit is unshadowed. Each later hit has a full
    // segment test to the point, including rays across the partition.
    double source(const Vec& p, const Hit& hit, bool shadow) {
        Vec d{lamp[0]-p[0], lamp[1]-p[1], lamp[2]-p[2]};
        const double dot = d[hit.axis] * hit.sign;
        if (dot <= 0 || power == 0) return 0;
        if (shadow) {
            shadows++;
            if (trace<true>(p, d, hit.object).object >= 0) return 0;
            sources++;
        }
        const double d2 = d[0]*d[0]+d[1]*d[1]+d[2]*d[2];
        return power * dot / (pi * d2 * std::sqrt(d2));
    }

    Profile batch(const Vec& point, const Hit& surface, Random& rng) {
        Profile sums{};
        for (int sample = 0; sample < paths; sample++) {
            Hit h = surface;
            Vec p = point, weight = reflectance(point, surface);
            for (int order = 1; order <= 24; order++) {
                double u = rng.unit(), v = rng.unit();
                if (order == 1) {
                    u = (sample % 8 + u) / 8;
                    v = (sample / 8 + v) / 16;
                }
                const double radius = std::sqrt(u);
                Vec d;
                d[h.axis] = h.sign * std::sqrt(1-u);
                d[(h.axis+1)%3] = radius * std::cos(2*pi*v);
                d[(h.axis+2)%3] = radius * std::sin(2*pi*v);
                segments++;
                h = trace<false>(p, d, h.object);
                if (h.object < 0) break; // black exterior
                if (h.depth <= eps) { stopped++; break; } // contact or inside solid
                for (int k = 0; k < 3; k++) p[k] += d[k] * h.depth;
                const auto& b = boxes[h.object];
                p[h.axis] = h.sign > 0 ? b.hi[h.axis] : b.lo[h.axis];
                const Vec rho = reflectance(p, h);
                for (int k = 0; k < 3; k++) weight[k] *= rho[k];
                if (weight == Vec{}) break;
                const double light = source(p, h, true);
                Vec& add = sums[order == 1 ? 0 : order <= 4 ? 1 : order <= 16 ? 2 : 3];
                for (int k = 0; k < 3; k++) add[k] += weight[k] * light;
            }
        }
        for (int i = 0; i < 4; i++)
            for (int k = 0; k < 3; k++)
                sums[i][k] = sums[i][k] / paths + (i ? sums[i-1][k] : 0);
        return sums;
    }
};

void checks() {
    World w{};
    w.lamp = {0, 2, 0};
    w.power = 12;
    const Hit bottom{0, 1, 1, 0};
    const Vec origin{}, up{0, 1, 0};
    const double direct = w.source(origin, bottom, false);
    require(std::abs(direct-3/pi) < 1e-14, "point normalization");
    w.power = 6;
    require(w.source(origin, bottom, false) * 2 == direct, "half power");
    w.power = 0;
    require(w.source(origin, bottom, false) == 0, "source removal");
    w.power = 12;
    w.count = 3;
    w.boxes[0] = {{-2,-1,-2},{2,0,2},{1,1,1},false};
    w.boxes[1] = {{-2,3,-2},{2,4,2},{1,1,1},false};
    w.boxes[2] = {{-2,1,-2},{2,1.001,2},{},false};
    Hit h = w.trace<false>(origin, up, 0);
    require(h.object == 2 && h.axis == 1 && h.sign == -1 && h.depth == 1, "first hit");
    require(w.source(origin, bottom, false) == direct && w.source(origin, bottom, true) == 0, "divider");
    Random rng{11};
    require(w.batch(origin, bottom, rng) == Profile{}, "black donor");
    w.count = 2;
    require(w.source(origin, bottom, true) == direct, "open segment");
    w.boxes[0].rho = Vec{};
    require(w.batch(origin, bottom, rng) == Profile{}, "black receiver");
    w.boxes[0].rho = {1,1,1};
    Random same = rng;
    auto full = w.batch(origin, bottom, rng);
    w.power = 6;
    auto half = w.batch(origin, bottom, same);
    require(full[0][0] > 0, "positive indirect");
    for (int i = 0; i < 4; i++)
        for (int k = 0; k < 3; k++)
            require(full[i][k] == 2 * half[i][k], "indirect power");
    std::cout << "PASS point attenuation, primary and donor shadows, nearest divider, black response, power\n";
}
}

int main(int argc, char** argv) try {
    if (argc == 1) { checks(); return 0; }
    require(argc == 6, "expected scene stone output seed pose");
    std::ifstream in(argv[1]);
    std::ifstream texture(argv[2], std::ios::binary);
    std::ofstream out(argv[3], std::ios::binary);
    const auto seed = std::stoull(argv[4]), pose = std::stoull(argv[5]);
    World w{};
    auto read = [&](Vec& v) { for (double& x : v) in >> x; };
    read(w.lamp);
    in >> w.power >> w.count;
    require(w.count == objects && w.power == 12, "unexpected scene");
    for (auto& b : w.boxes) {
        read(b.lo); read(b.hi); read(b.rho); in >> b.textured;
    }
    texture.read(reinterpret_cast<char*>(w.stone.data()), w.stone.size());
    require(texture.good() && in.good(), "invalid inputs");
    int n = 0;
    in >> n;
    require(n > 0 && n <= 1200, "unexpected sample count");
    for (int i = 0; i < n; i++) {
        std::uint64_t pixel;
        Hit hit;
        Vec point;
        in >> pixel >> hit.object >> hit.axis >> hit.sign;
        read(point);
        require(in.good() && pixel < 14400 && hit.object >= 0 && hit.object < objects &&
            hit.axis >= 0 && hit.axis < 3 && std::abs(hit.sign) == 1, "invalid primary");
        Random rng{Random::mix(Random::mix(seed) ^ Random::mix((pose << 32) | pixel))};
        for (int b = 0; b < batches; b++) {
            const auto profile = w.batch(point, hit, rng);
            static_assert(sizeof(profile) == 4*3*8);
            out.write(reinterpret_cast<const char*>(&profile), sizeof(profile));
        }
    }
    out.close();
    require(out.good(), "write failed");
    std::cout << n << ' ' << w.segments << ' ' << w.shadows << ' ' << w.sources << ' ' << w.stopped << '\n';
} catch (const std::exception& e) {
    std::cerr << e.what() << '\n';
    return 1;
}

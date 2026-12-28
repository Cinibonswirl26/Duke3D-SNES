# SPDX-License-Identifier: CC0-1.0
"""Render small solid models to pictures by sphere tracing. Used for creatures and
the hand-held tool, so every picture in the game comes from code in this folder."""
import numpy as np


def length(v):
    return np.sqrt((v * v).sum(-1))


def ball(p, c, r):
    return length(p - np.array(c)) - r


def egg(p, c, r):
    """Ellipsoid with radii r (a close bound, good enough for tracing)."""
    q, r = p - np.array(c), np.array(r, float)
    k0, k1 = length(q / r), length(q / (r * r))
    return k0 * (k0 - 1) / np.maximum(k1, 1e-6)


def rod(p, a, b, r0, r1=None):
    """Round-ended rod from a to b, radius r0 at a and r1 at b."""
    a, b = np.array(a, float), np.array(b, float)
    h = np.clip(((p - a) @ (b - a)) / ((b - a) @ (b - a)), 0, 1)
    return length(p - a - h[..., None] * (b - a)) - (r0 + ((r0 if r1 is None else r1) - r0) * h)


def drum(p, a, b, r, bevel=0.5):
    """Flat-ended cylinder from a to b."""
    a, b = np.array(a, float), np.array(b, float)
    half = np.linalg.norm(b - a) / 2
    axis = (b - a) / (2 * half)
    q = p - (a + b) / 2
    along = q @ axis
    d = np.stack([length(q - along[..., None] * axis) - r + bevel, np.abs(along) - half + bevel], -1)
    return np.minimum(d.max(-1), 0) + length(np.maximum(d, 0)) - bevel


def box(p, c, half, bevel=0.5):
    q = np.abs(p - np.array(c)) - (np.array(half, float) - bevel)
    return length(np.maximum(q, 0)) + np.minimum(q.max(-1), 0) - bevel


def ring(p, c, axis, big, small):
    axis = np.array(axis, float) / np.linalg.norm(axis)
    q = p - np.array(c)
    along = q @ axis
    return np.hypot(length(q - along[..., None] * axis) - big, along) - small


def turn(p, degrees):
    """Turn the model about the vertical (y) axis."""
    a = np.radians(degrees)
    c, s = np.cos(a), np.sin(a)
    return np.stack([p[..., 0] * c - p[..., 2] * s, p[..., 1], p[..., 0] * s + p[..., 2] * c], -1)


def render(parts, width, height, origin, direction, right, up, scale, light=(-0.5, 0.75, 0.6), samples=3):
    """parts(p) -> list of (distance, material). Returns (light 0-1, material, solid)
    maps of height x width; material -1 is empty. Supersampled."""
    w, h = width * samples, height * samples
    gx = (np.arange(w) + 0.5) / samples - width / 2
    gy = height / 2 - (np.arange(h) + 0.5) / samples
    d, r, u = (np.array(v, float) / np.linalg.norm(v) for v in (direction, right, up))
    p = np.array(origin, float) + (gx[None, :, None] * r + gy[:, None, None] * u) * scale
    dist = lambda q: np.min([f for f, _ in parts(q)], axis=0)            # noqa: E731
    alive = np.ones((h, w), bool)
    for _ in range(70):
        f = dist(p)
        alive &= f < 200
        p = np.where((alive & (f > 0.02))[..., None], p + d * np.minimum(f, 40)[..., None], p)
    hit = dist(p) < 0.15
    e = 0.05
    n = np.stack([dist(p + np.eye(3)[i] * e) - dist(p - np.eye(3)[i] * e) for i in range(3)], -1)
    n /= np.maximum(length(n), 1e-6)[..., None]
    all_parts = parts(p)
    which = np.argmin([f for f, _ in all_parts], axis=0)
    material = np.array([m for _, m in all_parts])[which]
    to_light = np.array(light, float) / np.linalg.norm(light)
    diffuse = np.clip(n @ to_light, 0, 1)
    shadow = np.ones((h, w))                      # soft contact shadow toward the light
    for t in (1.2, 2.5, 5.0):
        shadow = np.minimum(shadow, np.clip(dist(p + n * 0.3 + to_light * t) / t * 1.4, 0, 1))
    halfway = to_light - d
    halfway /= np.linalg.norm(halfway)
    shine = np.clip(n @ halfway, 0, 1) ** 22
    rim = np.clip(1 + n @ d, 0, 1) ** 3
    lit = 0.2 + 0.62 * diffuse * (0.35 + 0.65 * shadow) + 0.42 * shine * shadow + 0.16 * rim
    # Reduce: a pixel is solid if half its samples hit; it takes the commonest material.
    block = lambda a: a.reshape(height, samples, width, samples).swapaxes(1, 2).reshape(height, width, -1)  # noqa: E731
    hit, lit, material = block(hit), block(lit), block(material)
    out_m = np.full((height, width), -1)
    out_l = np.zeros((height, width))
    for y, x in zip(*np.nonzero(hit.mean(-1) >= 0.5)):
        m = material[y, x][hit[y, x]]
        best = np.bincount(m).argmax()
        out_m[y, x] = best
        out_l[y, x] = lit[y, x][hit[y, x]][m == best].mean()
    return out_l, out_m

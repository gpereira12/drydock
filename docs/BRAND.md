# Drydock Brand Guidelines

> **Tagline:** *"Lightweight container control, minus the bloat."*

---

## 1. Brand Positioning

Drydock is an open-source, precision-engineered desktop client for Docker and Colima. Its visual identity reflects what the software stands for: **clarity, low overhead, architectural precision, and developer respect**.

- **Tone of Voice:** Direct, technical, calm, and transparent. Never hype-driven or cluttered.
- **Visual Direction:** Minimalist Geometric (inspired by Linear, Raycast, and native macOS developer tools).

---

## 2. Logo System

| Asset | File | Usage |
| :--- | :--- | :--- |
| **App Icon (PNG)** | [`docs/brand/drydock-icon.png`](brand/drydock-icon.png) / [`build/appicon.png`](../../build/appicon.png) | macOS `.icns`, Windows `.ico`, Linux desktop icon, README hero |
| **Vector Mark (SVG)** | [`docs/brand/drydock-mark.svg`](brand/drydock-mark.svg) | In-app sidebar, favicon, small badges |
| **Horizontal Wordmark (SVG)** | [`docs/brand/drydock-wordmark.svg`](brand/drydock-wordmark.svg) | Documentation headers, release notes, social previews |

### Clearspace & Rules
- Maintain at least **25% of the mark's width** as clearspace around the logo.
- Do not stretch, rotate, add drop shadows, or recolor the cyan container module outside the approved palette.

---

## 3. Color Palette

### Surfaces & Borders (Dark Enterprise)
| Token | Hex | Role |
| :--- | :--- | :--- |
| `surface` | `#09090B` | Primary window canvas |
| `surface-elevated` | `#111114` | Sidebar & card surfaces |
| `surface-panel` | `#18181B` | Group headers & interactive panels |
| `border-subtle` | `#27272A` | 1px structural dividers |
| `border-strong` | `#3F3F46` | Hover & focus borders |

### Brand & Semantic Accents
| Token | Hex | Role |
| :--- | :--- | :--- |
| `accent` | `#38BDF8` | Maritime Cyan — primary brand highlight |
| `accent-muted` | `#0284C7` | Deep Cyan — gradient anchor |
| `status-running` | `#22C55E` | Active / healthy container state |
| `status-warning` | `#F59E0B` | Stop / restart caution state |
| `status-error` | `#EF4444` | Destructive actions & errors |

---

## 4. Typography

- **UI Sans:** System native (`-apple-system`, `Inter`, `Segoe UI`, `Roboto`) for crisp native rendering and zero font-loading delay.
- **Telemetry & IDs:** Monospace (`SF Mono`, `JetBrains Mono`, `ui-monospace`) for container IDs, ports, disk sizes, and log streams.

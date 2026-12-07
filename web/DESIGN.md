# Omarchy Setup — Design system

## Product direction

This landing page explains a migration layer for developers moving from Windows, WSL2, or Linux to Omarchy. The first visit should answer three questions quickly:

1. What problem does this solve? Rebuilding a workbench by hand.
2. How does it work? Scan, review, install, hydrate.
3. What is safe to carry? Portable intent and allowlisted secrets, not raw dotfiles.

## Visual language

- Mood: monochrome, editorial, precise, and anti-decorative. Hierarchy comes from weight, size, and negative space.
- Palette: obsidian `#000000`, paper white `#ffffff`, carbon `#111111`, graphite `#1c1c1c`, smoke `#454545`, and ash `#575757`.
- Typography: heavy display treatment for headings with Arial/system sans-serif for utility and body copy.
- Shape: flat surfaces, hairline rules, 4px cards, and 40px pill buttons. No gradients, shadows, glows, or chromatic accents.
- Texture: oversized ghost typography creates a focal point without adding an image dependency.
- Motion: oversized ghost words—`SCAN`, `MAP`, and `ARRIVE`—drift behind the hero in grayscale; reduced-motion users see a static canvas.

## UX structure

1. Hero: one promise, one primary action, and oversized ghost typography as the motion layer.
2. Signal bar: four short principles reinforce the safety boundary.
3. Idea: reframes migration as carrying intent, not files, using a label/headline/body editorial composition.
4. Three capabilities: scan, translate, hydrate.
5. Handoff: a three-step sequence that reduces installation anxiety.
6. Scope: included items and deliberate v1 exclusions build trust.
7. Closing: repeats the emotional promise and offers a low-friction return action.

## Content rules

- Say “v1 concept” where behavior is proposed rather than shipped.
- Keep the security claim narrow: the bundle uses an encrypted vault for allowlisted credentials; it is not a full backup.
- Prefer “hydrate” for the first-login continuation because it matches the project’s existing terminology.
- Do not claim pixel-perfect desktop replication or unattended network installs.

## Accessibility and responsive behavior

- Semantic `nav`, `main`, `section`, `article`, and `footer` structure.
- Visible text links and buttons with keyboard-friendly target sizes.
- Decorative ghost typography is marked `aria-hidden` and never carries product meaning.
- At tablet/mobile widths, navigation collapses, the feature grid stacks, and the editorial sections remain readable without horizontal page scroll.

## Implementation notes

- Kept to the existing Next.js app and Tailwind import; no dependencies or image assets were added.
- The page is server-rendered and uses only anchor navigation, so no client component is needed.
- All visual decoration is CSS; the motion layer uses transform-only typography drift and short entrance transitions.
- The hero intentionally avoids stacked badges, cards, and multiple competing actions; the centered headline owns the first viewport and ghost typography supplies the motion.

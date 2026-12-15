// The app's line icons are drawn in the runtime (@zenmd/runtime/icons), so an exported site draws the same ones.
// An icon only the app has (a site never shows it) is drawn here, the same way: a 24x24 viewBox at 16px, stroke
// currentColor, width 1.5, no fill, round caps and joins, built with DOM APIs.
import { icon as runtimeIcon, type IconName as RuntimeIconName } from "@zenmd/runtime/icons";

export type IconName = RuntimeIconName | "speech";

const SVG = "http://www.w3.org/2000/svg";

/** Icons of the app alone: the path data of each (the Agent panel's button is a plain speech bubble, not a sparkle). */
const APP_ICONS: Record<string, string[]> = {
  // a speech bubble: a rounded rectangle with its tail at the bottom left
  speech: ["M5 4h14a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1h-8l-5 4v-4H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1z"],
};

export function icon(doc: Document, name: IconName): SVGSVGElement {
  const paths = APP_ICONS[name];
  if (!paths) return runtimeIcon(doc, name as RuntimeIconName);
  const svg = doc.createElementNS(SVG, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("width", "16");
  svg.setAttribute("height", "16");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("class", "zen-icon");
  for (const d of paths) {
    const n = doc.createElementNS(SVG, "path");
    n.setAttribute("d", d);
    n.setAttribute("fill", "none");
    n.setAttribute("stroke", "currentColor");
    n.setAttribute("stroke-width", "1.5");
    n.setAttribute("stroke-linecap", "round");
    n.setAttribute("stroke-linejoin", "round");
    svg.append(n);
  }
  return svg;
}

// @vitest-environment happy-dom
// Tests for svgclean.js: the cleaner of an SVG file that steps puts into the page.
import { describe, expect, test } from "vitest";
// @ts-ignore plain JS module
import { cleanSvgText } from "./svgclean.js";
// @ts-ignore plain JS module
import { cleanSvg } from "../../lini/assets/lini.js";

const NS = `xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"`;
const wrap = (inner: string) => `<svg ${NS} viewBox="0 0 10 10">${inner}</svg>`;
const clean = (inner: string) => cleanSvgText(wrap(inner), document) as SVGSVGElement;
const has = (svg: Element, sel: string) => svg.querySelector(sel) !== null;
const PNG = "data:image/png;base64,iVBORw0KGgo=";

describe("cleanSvgText", () => {
  test("returns the svg root", () => {
    const svg = clean(`<rect id="a" width="1" height="1"/>`);
    expect(svg.localName).toBe("svg");
    expect(has(svg, "#a")).toBe(true);
  });

  test("removes script, foreignObject, iframe, object and embed", () => {
    const svg = clean(`<script>alert(1)</script><foreignObject><div>x</div></foreignObject><iframe/><object/><embed/><rect id="keep"/>`);
    for (const t of ["script", "foreignObject", "iframe", "object", "embed"]) expect(svg.getElementsByTagName(t).length).toBe(0);
    expect(has(svg, "#keep")).toBe(true);
  });

  test("removes on* attributes", () => {
    const svg = clean(`<rect id="a" onclick="x()" onload="y()" fill="red"/>`);
    const r = svg.querySelector("#a")!;
    expect(r.getAttribute("onclick")).toBeNull();
    expect(r.getAttribute("onload")).toBeNull();
    expect(r.getAttribute("fill")).toBe("red");
  });

  test("removes the on* attribute of the root too", () => {
    const svg = cleanSvgText(`<svg ${NS} onload="x()"><rect/></svg>`, document) as SVGSVGElement;
    expect(svg.getAttribute("onload")).toBeNull();
  });

  test("keeps # hrefs and drops outside ones", () => {
    const svg = clean(
      `<defs><rect id="a" width="1" height="1"/></defs><use id="u1" href="#a"/><use id="u2" xlink:href="#a"/>` +
        `<a id="l1" href="https://evil.example/"><text>t</text></a><a id="l2" xlink:href="javascript:alert(1)"><text>t</text></a>` +
        `<image id="i1" href="https://evil.example/x.png"/>`,
    );
    expect(svg.querySelector("#u1")!.getAttribute("href")).toBe("#a");
    expect(svg.querySelector("#u2")!.getAttribute("xlink:href")).toBe("#a");
    expect(svg.querySelector("#l1")!.getAttribute("href")).toBeNull();
    expect(svg.querySelector("#l2")!.getAttribute("xlink:href")).toBeNull();
    expect(svg.querySelector("#i1")!.getAttribute("href")).toBeNull();
  });

  test("removes a use that points outside the file", () => {
    const svg = clean(`<use id="out" href="other.svg#a"/><use id="nohref"/><use id="in" href="#a"/><rect id="a"/>`);
    expect(has(svg, "#out")).toBe(false);
    expect(has(svg, "#nohref")).toBe(false);
    expect(has(svg, "#in")).toBe(true);
  });

  test("keeps data:image href on an image only", () => {
    for (const mime of ["png", "jpeg", "gif", "webp"]) {
      const svg = clean(`<image id="i" href="data:image/${mime};base64,AAAA"/>`);
      expect(svg.querySelector("#i")!.getAttribute("href")).toBe(`data:image/${mime};base64,AAAA`);
    }
    const x = clean(`<image id="i" xlink:href="${PNG}"/>`);
    expect(x.querySelector("#i")!.getAttribute("xlink:href")).toBe(PNG);
    // not on another element, and not another type
    const svg = clean(`<use id="u" href="${PNG}"/><a id="a" href="${PNG}"><text>t</text></a><image id="s" href="data:image/svg+xml;base64,AAAA"/><image id="h" href="data:text/html;base64,AAAA"/>`);
    expect(has(svg, "#u")).toBe(false);
    expect(svg.querySelector("#a")!.getAttribute("href")).toBeNull();
    expect(svg.querySelector("#s")!.getAttribute("href")).toBeNull();
    expect(svg.querySelector("#h")!.getAttribute("href")).toBeNull();
  });

  test("removes animate, set and animateTransform that target an outside href", () => {
    const svg = clean(`<a id="a" href="#x"><animate id="an" attributeName="href" to="https://evil/"/><set id="se" attributeName="xlink:href" to="x"/><animate id="ok" attributeName="opacity" to="0"/></a>`);
    expect(has(svg, "#an")).toBe(false);
    expect(has(svg, "#se")).toBe(false);
    expect(has(svg, "#ok")).toBe(true);
  });

  test("style removed", () => {
    const svg = clean(`<style>body { display: none }</style><rect id="a" style="fill: red" fill="blue"/>`);
    expect(svg.getElementsByTagName("style").length).toBe(0);
    expect(svg.querySelector("#a")!.getAttribute("style")).toBe("fill: red");
  });

  test("keeps ids as they are", () => {
    const svg = clean(`<g id="Step-1" class="step"><title>T</title></g>`);
    expect(svg.querySelector("#Step-1")).not.toBeNull();
  });

  test("throws on a parse error and on a non-svg root", () => {
    expect(() => cleanSvgText("<svg><g></svg>", document)).toThrow();
    expect(() => cleanSvgText("not xml", document)).toThrow();
    expect(() => cleanSvgText(`<html xmlns="http://www.w3.org/1999/xhtml"><body/></html>`, document)).toThrow();
  });
});

describe("the copies agree", () => {
  // The shared rules: what lini's cleanSvg keeps or drops, svgclean keeps or drops the same way.
  const fixtures: Record<string, string> = {
    script: `<script>alert(1)</script><rect id="k"/>`,
    foreignObject: `<foreignObject><div>x</div></foreignObject><rect id="k"/>`,
    frames: `<iframe/><object/><embed/><rect id="k"/>`,
    handlers: `<rect id="k" onclick="x()" onmouseover="y()"/>`,
    outsideHref: `<a id="k" href="https://evil.example/"><text>t</text></a><image id="i" href="https://evil.example/x.png"/>`,
    hashHref: `<defs><rect id="a"/></defs><use id="k" href="#a"/><use id="k2" xlink:href="#a"/>`,
    outsideUse: `<use id="k" href="other.svg#a"/>`,
    animate: `<a href="#x"><animate id="k" attributeName="href" to="https://evil/"/><animate id="k2" attributeName="opacity" to="0"/></a>`,
  };
  const shape = (svg: Element) =>
    [svg, ...svg.querySelectorAll("*")].map((e) => {
      const attrs = [...e.attributes].map((a) => `${a.name}=${a.value}`).sort().join(",");
      return `${e.localName}[${attrs}]`;
    });
  for (const [name, inner] of Object.entries(fixtures)) {
    test(name, () => {
      const a = shape(cleanSvg(wrap(inner), document));
      const b = shape(cleanSvgText(wrap(inner), document));
      expect(b).toEqual(a);
    });
  }
});

describe("keepStyle", () => {
  const css = (svg: Element) => [...svg.querySelectorAll("style")].map((s) => s.textContent ?? "").join("\n");
  const keep = (inner: string) => cleanSvgText(wrap(inner), document, { keepStyle: true }) as SVGSVGElement;

  test("style elements go by default and stay with keepStyle", () => {
    expect(has(clean(`<style>.a{fill:red}</style><rect/>`), "style")).toBe(false);
    const svg = keep(`<style>.a{fill:red}</style><rect class="a"/>`);
    expect(css(svg)).toContain(".a{fill:red}");
  });

  test("keepStyle drops @import and outside url()", () => {
    const svg = keep(
      `<style>@import url("https://evil.example/a.css");@import "b.css";\n` +
        `.a{fill:red;background:url(https://evil.example/x.png)}.b{fill:url('x.svg#g')}.c{cursor:url( "//evil.example/c.cur" ), auto}` +
        `.d{fill:url(#grad);filter:url(#blur)}@font-face{font-family:f;src:url(data:font/woff2;base64,AAAA)}` +
        `.e{background:image-set("x.png" 1x)}</style><rect/>`,
    );
    const out = css(svg);
    expect(out).not.toMatch(/@import/i);
    expect(out).not.toMatch(/evil\.example|x\.svg|b\.css|x\.png|data:font|image-set/i);
    expect(out).toContain("url(#grad)");
    expect(out).toContain("url(#blur)");
    expect(out).toContain(".a{fill:red;");
  });

  test("css escapes cannot hide a url or an import", () => {
    const svg = keep(`<style>.a{background:\\75rl(https://evil.example/x.png)}@\\69mport "x.css";.k{fill:red}</style><rect/>`);
    expect(css(svg)).not.toMatch(/evil\.example|x\.css/);
  });

  test("the rest is still removed with keepStyle on", () => {
    const svg = keep(
      `<style>.k{fill:red}</style><script>alert(1)</script><foreignObject><div/></foreignObject><iframe/>` +
        `<rect id="r" onclick="x()"/><a id="l" href="https://evil.example/"><text>t</text></a><use id="u" href="other.svg#a"/>`,
    );
    for (const t of ["script", "foreignObject", "iframe"]) expect(svg.getElementsByTagName(t).length).toBe(0);
    expect(svg.querySelector("#r")!.getAttribute("onclick")).toBeNull();
    expect(svg.querySelector("#l")!.getAttribute("href")).toBeNull();
    expect(has(svg, "#u")).toBe(false);
    expect(has(svg, "style")).toBe(true);
  });

  test("two style elements are both kept and cleaned", () => {
    const svg = keep(`<style>.a{fill:red}</style><g><style>@import "z.css";.b{fill:blue}</style></g>`);
    expect(svg.querySelectorAll("style").length).toBe(2);
    expect(css(svg)).not.toContain("z.css");
    expect(css(svg)).toContain(".b{fill:blue}");
  });
});

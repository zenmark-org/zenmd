import { expect, test } from "vitest";
import * as lint from "./index";

test("lint exports no renderConsole: problems are the Inspector's Problems tab (ui/editor-panels)", () => {
  expect("renderConsole" in lint).toBe(false);
  expect(Object.keys(lint).sort()).toEqual(["alertRange", "backdrop", "clearMarks", "flash", "issueList", "markText", "renderPanel", "severityOf", "titleOf"]);
});

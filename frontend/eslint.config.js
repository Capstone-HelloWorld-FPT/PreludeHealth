//  @ts-check

import { tanstackConfig } from "@tanstack/eslint-config"
import pluginQuery from "@tanstack/eslint-plugin-query"

export default [
  ...tanstackConfig,
  ...pluginQuery.configs["flat/recommended"],
  {
    rules: {
      "import/no-cycle": "off",
      "import/order": "off",
      "import/consistent-type-specifier-style": "off",
      "sort-imports": "off",
      "@typescript-eslint/array-type": "off",
      "@typescript-eslint/require-await": "off",
    },
  },
  {
    ignores: [
      "eslint.config.js",
      ".prettierrc",
      ".output",
      "src/routeTree.gen.ts",
    ],
  },
]

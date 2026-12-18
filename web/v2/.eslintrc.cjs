// V2.4-P1 依赖隔离规则：业务层与 core 禁止直接依赖 Three.js。
// 注：仓库无 npm 依赖，ESLint 规则作为声明式契约；实际机器校验由 tools/check-layer-deps.cjs（AST）执行。
module.exports = {
  root: true,
  env: { browser: true, es2022: true, node: true },
  parserOptions: { ecmaVersion: 2022, sourceType: "script" },
  overrides: [
    {
      files: [
        "*.js",
        "core/*.js",
        "renderers/svg25d/*.js"
      ],
      rules: {
        "no-restricted-imports": ["error", {
          patterns: [
            { group: ["three", "three/*", "@three/*"], message: "业务/兼容/Core 层禁止 import Three.js；请使用 core/* 接口。" }
          ]
        }],
        "no-restricted-syntax": ["error",
          { selector: "MemberExpression[object.name='THREE']", message: "禁止 THREE.* 直接引用。" },
          { selector: "CallExpression[callee.name='require'][arguments.0.value='three']", message: "禁止 require('three')。" },
          { selector: "CallExpression[callee.type='Import'][arguments.0.value='three']", message: "禁止 import('three')。" }
        ]
      }
    },
    {
      // WebGL Renderer 是唯一允许 import three 的白名单目录（P2 起）。
      files: ["renderers/webgl/**/*.js"],
      rules: {}
    }
  ]
};

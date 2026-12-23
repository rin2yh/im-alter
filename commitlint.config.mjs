export default {
  extends: ['@commitlint/config-conventional'],
  // tagpr prefixes the commits on its release PRs with "[tagpr]".
  ignores: [(message) => message.startsWith('[tagpr] ')],
  rules: {
    'type-enum': [2, 'always', ['feat', 'fix', 'docs', 'refactor', 'test', 'ci', 'build', 'chore']],
  },
}

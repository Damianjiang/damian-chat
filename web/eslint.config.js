import buildConfig from 'eslint-config-vuetify'

export default await buildConfig(
  {

    files: ['src/stores/**/*.ts'],
    rules: {
      'unicorn/no-this-outside-of-class': 'off',
    },
  },
  {
    files: ['src/**/*.vue'],
    rules: {
      'vue/custom-event-name-casing': ['error', 'kebab-case', { ignores: ['update:modelValue'] }],
    },
  },
)

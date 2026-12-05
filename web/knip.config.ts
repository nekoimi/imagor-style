import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  entry: ['src/routes/**/*.{ts,tsx}'],
  ignore: ['src/components/ui/**'],
}

export default config

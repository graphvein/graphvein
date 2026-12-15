/** @type {import('@sveltejs/kit').Config} */
const config = {
	preprocess: [],
	kit: {
		// Values of keys the generated configuration does not depend on are not read.
		version: {
			name: (() => {
				return Date.now().toString();
			})(),
			pollInterval: 60000
		}
	},
	onwarn: (warning, handler) => {
		handler(warning);
	}
};

export default config;

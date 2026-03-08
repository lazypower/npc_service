/** @type {import('tailwindcss').Config} */
export default {
	content: ['./src/**/*.{html,js,svelte,ts}'],
	theme: {
		extend: {
			colors: {
				// Graph node colors
				npc: {
					DEFAULT: '#6366f1', // indigo-500
					light: '#818cf8'
				},
				entity: {
					DEFAULT: '#f59e0b', // amber-500
					light: '#fbbf24'
				},
				claim: {
					DEFAULT: '#6b7280', // gray-500
					light: '#9ca3af'
				}
			}
		}
	},
	plugins: []
};

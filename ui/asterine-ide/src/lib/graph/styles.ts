import type { StylesheetStyle } from 'cytoscape';

export const nodeStyles: StylesheetStyle[] = [
	{
		selector: 'node[type="npc"]',
		style: {
			'background-color': '#6366f1', // indigo-500
			label: 'data(name)',
			shape: 'ellipse',
			width: 60,
			height: 60,
			'text-valign': 'bottom',
			'text-halign': 'center',
			'text-margin-y': 8,
			'font-size': '12px',
			color: '#e5e7eb',
			'text-outline-color': '#111827',
			'text-outline-width': 2
		}
	},
	{
		selector: 'node[type="entity"]',
		style: {
			'background-color': '#f59e0b', // amber-500
			label: 'data(canonical_name)',
			shape: 'round-rectangle',
			width: 80,
			height: 40,
			'text-valign': 'center',
			'text-halign': 'center',
			'font-size': '11px',
			color: '#111827',
			'text-wrap': 'wrap',
			'text-max-width': '70px'
		}
	},
	{
		selector: 'node[type="claim"]',
		style: {
			'background-color': '#6b7280', // gray-500
			label: 'data(text)',
			shape: 'round-rectangle',
			width: 100,
			height: 50,
			'text-valign': 'center',
			'text-halign': 'center',
			'font-size': '10px',
			color: '#f3f4f6',
			'text-wrap': 'ellipsis',
			'text-max-width': '90px'
		}
	},
	{
		selector: 'node:selected',
		style: {
			'border-width': 3,
			'border-color': '#10b981' // emerald-500
		}
	},
	{
		selector: 'node:active',
		style: {
			'overlay-opacity': 0.2
		}
	},
	// Inaccessible entity (knowledge filter active, NPC cannot see this entity)
	{
		selector: 'node[type="entity"][accessible="false"]',
		style: {
			'background-color': '#4b5563', // gray-600
			color: '#f9fafb', // gray-50
			'text-outline-color': '#1f2937',
			'text-outline-width': 1,
			opacity: 0.7
		}
	},
	// Inaccessible claim (knowledge filter active, NPC cannot see this claim)
	{
		selector: 'node[type="claim"][accessible="false"]',
		style: {
			'background-color': '#374151', // gray-700
			color: '#f9fafb', // gray-50
			'text-outline-color': '#1f2937',
			'text-outline-width': 1,
			opacity: 0.7
		}
	}
];

export const edgeStyles: StylesheetStyle[] = [
	{
		selector: 'edge',
		style: {
			width: 2,
			'line-color': '#4b5563', // gray-600
			'target-arrow-color': '#4b5563',
			'target-arrow-shape': 'triangle',
			'curve-style': 'bezier',
			label: 'data(type)',
			'font-size': '9px',
			color: '#9ca3af',
			'text-rotation': 'autorotate',
			'text-margin-y': -10
		}
	},
	{
		selector: 'edge:selected',
		style: {
			'line-color': '#10b981',
			'target-arrow-color': '#10b981',
			width: 3
		}
	}
];

export const allStyles: StylesheetStyle[] = [...nodeStyles, ...edgeStyles];

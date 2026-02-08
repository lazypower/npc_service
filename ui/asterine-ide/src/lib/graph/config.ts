import type { LayoutOptions } from 'cytoscape';

export const layoutOptions: LayoutOptions = {
	name: 'cose-bilkent',
	// @ts-expect-error - cose-bilkent specific options
	quality: 'proof',
	nodeDimensionsIncludeLabels: true,
	animate: false,
	idealEdgeLength: 100,
	nodeRepulsion: 4500,
	nestingFactor: 0.1,
	gravity: 0.25,
	numIter: 2500,
	tile: true,
	tilingPaddingVertical: 10,
	tilingPaddingHorizontal: 10
};

export const zoomOptions = {
	min: 0.1,
	max: 3,
	sensitivity: 0.2
};

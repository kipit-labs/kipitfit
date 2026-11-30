/** The id of a live exercise card, for the live rail's links to it. */
export const exerciseId = (key: number) => `exercise-${key}`;
/** The id of a set's row in the live workout, to move the focus to it. */
export const rowId = (key: number, j: number) => `set-${key}-${j}`;

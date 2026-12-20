import type { CSSProperties, ReactNode } from 'react';
import classes from './PageColumn.module.css';
import { HONEYCOMB_MASK, HONEYCOMB_TILE_SIZE } from './honeycomb';

const patternVars = {
    '--pattern': HONEYCOMB_MASK,
    '--pattern-size': HONEYCOMB_TILE_SIZE,
} as CSSProperties;

export function PageColumn({ children }: { children: ReactNode }) {
    return (
        <div className={classes.area}>
            <div className={classes.pattern} style={patternVars} aria-hidden />
            <div className={classes.column}>
                <div className={classes.content}>{children}</div>
            </div>
        </div>
    );
}

// Glance entry point: renders React Bits' SoftAurora (unmodified, see SoftAurora.jsx) into a
// plain DOM element so the rest of Glance doesn't need React. Calling it again re-renders with new props.
import { render } from 'preact';
import SoftAurora from './SoftAurora.jsx';

export function mountSoftAurora(container, props) {
  render(<SoftAurora {...props} />, container);
}

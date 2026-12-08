// Imports a file that is not there.
import { gone } from "./not-there";

export default function Missing() {
  return <p>{gone}</p>;
}

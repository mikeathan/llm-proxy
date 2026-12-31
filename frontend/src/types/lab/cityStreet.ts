// The streets of a city as its cars drive them (lab/city/street).

/** A way that closes in itself, in metres of the city: up one side of a street and down the other. */
export interface CityTrack {
  /** The street it belongs to: the cars of one street pass each other, those of two do not. */
  lane: number
  long: number
  /** The crossing each place lies in, every other metre of the way (tracks.ts, NOTED); -1 for none. */
  crossing: Int32Array
  /** Where one is so far along it. */
  at(s: number, into: { x: number; z: number }): { x: number; z: number }
}
/** Whose turn it is where streets meet: the lane that may go in, the one that asks to in this step and the one that did in the last, how many cars are in it and for how long it has been that lane's. */
export interface CityCrossing { holder: number; wants: number; waiting: number; inside: number; since: number }

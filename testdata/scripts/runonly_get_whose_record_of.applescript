set L to {1, 2, 3}
set R to {a:2, b:3}
set x to items of L whose it < (get a of R)
set y to {a:b} of R
set r1 to 0.5
set c to (round (256 * r1) rounding down)
set d to round (256 * r1) rounding down
set z to {a:b, b:a} of R
set q to (L contains (get a of R))

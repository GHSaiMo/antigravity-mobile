package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class OdometerTextTest {

    @Test
    fun tokenize_separatesPrefixAndRightAlignedBody() {
        val tok = OdometerMath.tokenize("$6,113.67")
        assertEquals(listOf('$'), tok.prefix)
        assertEquals("6,113.67".toList(), tok.body)

        val noDigits = OdometerMath.tokenize("--")
        assertEquals(false, noDigits.hasDigits)
    }

    @Test
    fun plan_keepsLeadingUnchangedDigitsStaticAndRollsChangedDigits() {
        val existing = mapOf(6 to 2f, 5 to 3f, 4 to 4f, 2 to 4f, 1 to 7f)
        val plan = OdometerMath.plan(
            oldText = "234.47M",
            newText = "234.89M",
            oldNumeric = 234_470_000.0,
            newNumeric = 234_890_000.0,
            existingTargetPositions = existing
        )
        assertEquals(1, plan.direction)
        val byRight = plan.slotUpdates.associateBy { it.rightIndex }
        assertEquals(0, byRight[6]!!.steps) // '2'
        assertEquals(0, byRight[5]!!.steps) // '3'
        assertEquals(0, byRight[4]!!.steps) // '4'
        assertEquals(4, byRight[2]!!.steps) // '4' -> '8'
        assertEquals(2, byRight[1]!!.steps) // '7' -> '9'
    }

    @Test
    fun plan_triggersCarryRevolutionOnLowerSameDigitWhenHigherDigitChanges() {
        val existing = mapOf(6 to 2f, 5 to 3f, 4 to 4f, 2 to 4f, 1 to 7f)
        val plan = OdometerMath.plan(
            oldText = "234.47M",
            newText = "238.47M",
            oldNumeric = 234_470_000.0,
            newNumeric = 238_470_000.0,
            existingTargetPositions = existing
        )
        val byRight = plan.slotUpdates.associateBy { it.rightIndex }
        assertEquals(0, byRight[6]!!.steps)
        assertEquals(0, byRight[5]!!.steps)
        assertEquals(4, byRight[4]!!.steps) // '4' -> '8'
        assertEquals(10, byRight[2]!!.steps) // carry full turn
        assertEquals(10, byRight[1]!!.steps) // carry full turn
    }

    @Test
    fun plan_handlesDecreasingDirectionWhenSelectingEarlierDay() {
        val existing = mapOf(6 to 2f, 5 to 3f, 4 to 8f, 2 to 9f, 1 to 1f)
        val plan = OdometerMath.plan(
            oldText = "238.91M",
            newText = "234.47M",
            oldNumeric = 238_910_000.0,
            newNumeric = 234_470_000.0,
            existingTargetPositions = existing
        )
        assertEquals(-1, plan.direction)
        val byRight = plan.slotUpdates.associateBy { it.rightIndex }
        assertEquals(0, byRight[6]!!.steps)
        assertEquals(0, byRight[5]!!.steps)
        assertEquals(-4, byRight[4]!!.steps) // 8 -> 4 downward
        assertEquals(-5, byRight[2]!!.steps) // 9 -> 4 downward
        assertEquals(-4, byRight[1]!!.steps) // 1 -> 0 -> 9 -> 8 -> 7 downward
    }

    @Test
    fun plan_handlesDigitExpansionAcrossOrderOfMagnitude() {
        // 99.85M -> 101.20M: right indices keep .85M / .20M and 99 / 01 aligned, new '1' enters at r=6.
        val existing = mapOf(5 to 9f, 4 to 9f, 2 to 8f, 1 to 5f)
        val plan = OdometerMath.plan(
            oldText = "99.85M",
            newText = "101.20M",
            oldNumeric = 99_850_000.0,
            newNumeric = 101_200_000.0,
            existingTargetPositions = existing
        )
        val byRight = plan.slotUpdates.associateBy { it.rightIndex }
        assertNotNull(byRight[6]!!.initialPositionIfNew)
        assertEquals(3, byRight[6]!!.steps) // new '1' rolls in 3 steps
        assertNull(byRight[5]!!.initialPositionIfNew)
        assertEquals(1, byRight[5]!!.steps) // 9 -> 0
        assertEquals(2, byRight[4]!!.steps) // 9 -> 1
        assertEquals(4, byRight[2]!!.steps) // 8 -> 2
        assertEquals(5, byRight[1]!!.steps) // 5 -> 0
    }

    @Test
    fun reelFrame_keepsTargetDigitCenteredAcrossEaseOutTailWithoutBlanking() {
        // Upward roll approaching integer 2 (previously blanked out when frac >= 0.9995)
        val tailUp = OdometerMath.reelFrame(1.9996f)
        assertEquals(2, tailUp.primaryDigit)
        assertEquals(0.0004f, tailUp.primaryOffsetFactor, 1e-4f)
        assertEquals(false, tailUp.showNeighbor)

        // Exact resting integer 2
        val exact = OdometerMath.reelFrame(2.0f)
        assertEquals(2, exact.primaryDigit)
        assertEquals(0.0f, exact.primaryOffsetFactor, 1e-4f)
        assertEquals(false, exact.showNeighbor)

        // Downward roll approaching integer 2 from above
        val tailDown = OdometerMath.reelFrame(2.0004f)
        assertEquals(2, tailDown.primaryDigit)
        assertEquals(-0.0004f, tailDown.primaryOffsetFactor, 1e-4f)
        assertEquals(false, tailDown.showNeighbor)

        // Wrap-around across 9 -> 0 and negative -> 0
        val wrapNineToZero = OdometerMath.reelFrame(9.9996f)
        assertEquals(0, wrapNineToZero.primaryDigit)
        assertEquals(0.0004f, wrapNineToZero.primaryOffsetFactor, 1e-4f)

        val negToZero = OdometerMath.reelFrame(-0.0004f)
        assertEquals(0, negToZero.primaryDigit)
        assertEquals(0.0004f, negToZero.primaryOffsetFactor, 1e-4f)

        // Midpoint continuity across 1.4999 -> 1.5001
        val beforeMid = OdometerMath.reelFrame(1.4999f)
        val afterMid = OdometerMath.reelFrame(1.5001f)
        assertEquals(1, beforeMid.primaryDigit)
        assertEquals(2, beforeMid.neighborDigit)
        assertEquals(true, beforeMid.showNeighbor)
        assertEquals(2, afterMid.primaryDigit)
        assertEquals(1, afterMid.neighborDigit)
        assertEquals(true, afterMid.showNeighbor)
        assertEquals(beforeMid.neighborOffsetFactor, afterMid.primaryOffsetFactor, 1e-3f)
        assertEquals(beforeMid.primaryOffsetFactor, afterMid.neighborOffsetFactor, 1e-3f)
    }
}

package io.github.voobrazimoe.trilogy;

import java.util.Arrays;

public final class IllusionsGameTest {
    static void check(boolean value) { if (!value) throw new AssertionError(); }
    public static void main(String[] args) {
        IllusionsGame game=new IllusionsGame();
        SemanticUi ui=new SemanticUi(game);
        ui.update(SemanticUi.SELECTOR,0,0);
        check(ui.actions().length==5);
        int[] codes={59,60,61,62,68}; // F1 to F4 and F10
        for (int i=0;i<codes.length;i++) check(ui.code(ui.actions()[i])==codes[i]);
        ui.update(SemanticUi.OPTIONS,0,0);
        check(Arrays.equals(ui.actions(),new String[]{"Up","Down","Select","Back"}));
        for (int t=0;t<4;t++) {
            check(game.tableName(t)!=null);
            int c=game.sideColour(t), high=0, low=255;
            for (int shift=0;shift<24;shift+=8) { high=Math.max(high,c>>shift&255); low=Math.min(low,c>>shift&255); }
            check(high>=0x50 && high<0x68 && high-low<0x30); // muted, as in the other games
        }
        check(game.tableName(4)==null);
        System.out.println("PASS: the menu's cards, keys and the sides' colors");
    }
}

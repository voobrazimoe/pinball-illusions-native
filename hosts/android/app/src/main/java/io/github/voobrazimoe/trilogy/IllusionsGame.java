package io.github.voobrazimoe.trilogy;

/** The engine numbers the four tables 0 to 3. */
final class IllusionsGame extends Game {
    private static final String[] TABLES={"Law 'n Justice","Babewatch","Extreme Sports","The Vikings"};
    private static final String[] CARDS={TABLES[0],TABLES[1],TABLES[2],TABLES[3],"Settings"};
    private static final int[] SIDES={
            0xff2c3a58, // Law 'n Justice: police blue
            0xff54482e, // Babewatch: sand
            0xff30503c, // Extreme Sports: grass
            0xff56342c, // The Vikings: rust
    };
    private static boolean known(int table) { return table>=0 && table<TABLES.length; }
    @Override String[] title() { return new String[]{"Pinball","Illusions"}; }
    @Override String logTag() { return "PinballIllusions"; }
    @Override String tableName(int table) { return known(table) ? TABLES[table] : null; }
    @Override int sideColour(int table) { return known(table) ? SIDES[table] : 0xff000000; }
    @Override String[] cards(int table) { return CARDS; }
    @Override int cardCode(int index) { return index==4 ? 68 : 59+index; } // F10
    @Override String cardHint(int index) { return index==4 ? "F10" : "F"+(index+1); }
    @Override String importHelp() {
        return "Select the GOG installer, or the folder with your original game: the DOS CD version or an installed GOG copy.";
    }
    @Override String secondAction() { return "Import GOG installer"; }
    @Override String secondBusy() { return "Importing…"; }
}

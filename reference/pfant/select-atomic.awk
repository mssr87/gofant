# Select the reference records in their original catalog order.
NR % 2 == 1 {
    element = substr($0, 1, 3)
    wave = substr($0, 5, 10) + 0
    iron = (element == "FE1" && wave == 6556.787)
    if (iron ||
        (element == "CR2" && wave == 6556.946) ||
        (element == "TI1" && wave == 6549.896) ||
        (element == "SI1" && wave == 6556.830)) {
        header[++count] = $0
        if (getline != 1 || NF < 8) exit 1
        if (iron) {
            ironCount++
            print header[count] > "atomic-line.dat"
            $8 = 1
            print > "atomic-line.dat"
        }
        row[count] = $0
    }
}
END {
    if (ironCount != 1 || count != 4) exit 1
    for (i = 1; i <= count; i++) {
        print header[i] > "atomic-blend.dat"
        $0 = row[i]
        $8 = (i == count ? 1 : 0)
        print > "atomic-blend.dat"
    }
}

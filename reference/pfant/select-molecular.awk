# Keep the first MgH vibrational band, including all of its rotational lines.
NR == 1 {
    print 1
    next
}
NR == 2 {
    print "MgH"
    next
}
NR == 3 {
    print 1
    next
}
NR == 4 {
    if ($0 !~ /^MgH /) exit 1
    split($0, sections, "#")
    split(sections[3], bands, "|")
    print sections[1] "#" sections[2] "#" bands[1]
    next
}
NR <= 7 { print; next }
NR <= 12 { print $1; next }
$5 == 1 {
    $5 = 9
    print
    found = 1
    exit
}
{ print }
END { if (!found) exit 1 }
